import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import urllib.error
import urllib.request


class Service:
    def __init__(self, binary, data):
        self.binary, self.data = binary, data

    def __enter__(self):
        self.proc = subprocess.Popen([self.binary, '-port', '0', '-data', self.data], stderr=subprocess.PIPE, text=True)
        line = self.proc.stderr.readline().strip()
        try:
            self.url = 'http://' + line.split('listening ')[1]
        except IndexError:
            self.__exit__()
            raise RuntimeError(line)
        return self

    def __exit__(self, *exc):
        if self.proc.poll() is None:
            self.proc.terminate()
        try:
            self.proc.wait(timeout=3)
        except subprocess.TimeoutExpired:
            self.proc.kill()
            self.proc.wait()
        self.proc.stderr.close()

    def call(self, path, data=None, headers=None):
        request = urllib.request.Request(self.url + path, data=data, headers=headers or {})
        try:
            with urllib.request.urlopen(request, timeout=15) as response:
                return response.status, response.headers, response.read()
        except urllib.error.HTTPError as error:
            with error:
                return error.code, error.headers, error.read()

    def post(self, value):
        return self.call('/v1/build', json.dumps(value).encode(), {'Content-Type': 'application/json'})

    def demo(self):
        status, _, data = self.call('/v1/example')
        assert status == 200
        return json.loads(data)


def receipt(result):
    status, headers, body = result
    assert status in (200, 201), (status, body)
    row = json.loads(body)
    assert headers['Location'] == row['artifact'] == '/v1/artifacts/' + row['digest']
    return row


def fetch(s, row):
    status, headers, blob = s.call(row['artifact'])
    assert status == 200 and len(blob) == row['bytes']
    assert hashlib.sha256(blob).hexdigest() == row['digest']
    assert headers['ETag'] == '"' + row['digest'] + '"'
    return blob


def contract(s):
    assert s.call('/healthz')[0] == 200
    assert s.call('/v1/build', b'{}')[0] == 415
    json_type = {'Content-Type': 'application/json'}
    assert s.call('/v1/build', b'{"unknown": 1}', json_type)[0] == 400
    assert s.call('/v1/build', b'{} {}', json_type)[0] == 400
    assert s.call('/v1/build', b'{"space":"' + b' '*((3<<20)+1) + b'"}', json_type)[0] == 413
    assert s.call('/v1/artifacts/absent')[0] == 404


def main():
    mode = sys.argv[1] if len(sys.argv) > 1 else 'all'
    if mode not in ('product', 'persistence', 'contract', 'all'):
        raise SystemExit('mode: product | persistence | contract | all')
    with tempfile.TemporaryDirectory(prefix='media-workflow-') as root:
        binary, data = Path(root)/'server', Path(root)/'artifacts'
        subprocess.run(['go','build','-o',str(binary),'./cmd/server'], check=True)
        with Service(binary, data) as s:
            if mode in ('contract', 'all'):
                contract(s)
            if mode in ('product', 'all'):
                check_product(s)
            if mode in ('persistence', 'all'):
                example = s.demo()
                with concurrent.futures.ThreadPoolExecutor(2) as pool:
                    results = list(pool.map(s.post, [example, example]))
                assert [receipt(x) for x in results][0] == [receipt(x) for x in results][1]
                row = receipt(results[0]); stock = fetch(s, row)
                assert not list(data.glob('.staging-*'))
                assert s.call(row['artifact'], headers={'If-None-Match':'"' + row['digest'] + '"'})[0] == 304
                code, headers, prefix = s.call(row['artifact'], headers={'Range':'bytes=0-7'})
                assert code == 206 and prefix == stock[:8]
        if mode in ('persistence', 'all'):
            with Service(binary, data) as s:
                assert fetch(s,row) == stock
                (data/row['digest']).write_bytes(b'corrupted')
                assert s.call(row['artifact'])[0] == 409
    print(mode + ': passed; temporary listener closed')


import base64
import io
import struct
import wave
import zipfile


def unpack(s, r):
    row=receipt(s.post(r))
    with zipfile.ZipFile(io.BytesIO(fetch(s,row))) as z:
        assert set(z.namelist())=={'edit.json','period.wav'} and z.testzip() is None
        edit=json.loads(z.read('edit.json'))
        with wave.open(io.BytesIO(z.read('period.wav'))) as w:
            channels, count = w.getnchannels(), w.getnframes()
            assert channels==2 and w.getframerate()==8000 and w.getsampwidth()==2
            samples=struct.unpack(f'<{count*channels}h',w.readframes(count))
    return edit,samples


def check_product(s):
    r=s.demo()
    e,p=unpack(s,r)
    assert e['Schema']=='loop-master/v1' and e['Selected']['Evaluated']>1
    assert r['MinPeriod']<=e['PeriodFrames']<=r['MaxPeriod'] and e['PeriodFrames']==len(p)//2
    span=e['Selected']['Span']
    assert span['End']-span['Start']-r['Fade']==e['PeriodFrames']
    assert e['OriginFrame']==span['Start']+r['Fade']
    assert abs(max(abs(x) for x in p)/32768-r['TargetPeak']) <= 1/32768
    assert e['OutputJump']==max(abs(p[c]-p[c-2])/32768 for c in range(2))
    for c, meter in enumerate(e['ChannelMeters']):
        assert meter['Peak'] == max(abs(x) for x in p[c::2])/32768
    r['Fade']=0;r['TargetPeak']=0
    e,p=unpack(s,r)
    with wave.open(io.BytesIO(base64.b64decode(r['WAV']))) as w:
        w.setpos(e['Selected']['Span']['Start'])
        assert w.readframes(e['PeriodFrames'])==struct.pack(f'<{len(p)}h',*p)
    r['MinPeriod']=r['MaxPeriod']=700
    assert s.post(r)[0]==422
    r=s.demo();r['WAV']=base64.b64encode(b'RIFFshort').decode()
    assert s.post(r)[0]==422


if __name__ == '__main__':
    main()
