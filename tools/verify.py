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

    def post_pack(self, value):
        return self.call('/v1/packs', json.dumps(value).encode(), {'Content-Type': 'application/json'})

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
    if mode not in ('product', 'persistence', 'contract', 'pack', 'all'):
        raise SystemExit('mode: product | persistence | contract | pack | all')
    with tempfile.TemporaryDirectory(prefix='media-workflow-') as root:
        binary, data = Path(root)/'server', Path(root)/'artifacts'
        subprocess.run(['go','build','-o',str(binary),'./cmd/server'], check=True)
        with Service(binary, data) as s:
            if mode in ('contract', 'all'):
                contract(s)
            if mode in ('product', 'all'):
                check_product(s)
            if mode in ('pack', 'all'):
                check_pack(s)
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


def mono_wav(rate, samples):
    data = struct.pack(f'<{len(samples)}h', *samples)
    header = b'RIFF' + struct.pack('<I', 36 + len(data)) + b'WAVEfmt '
    header += struct.pack('<IHHIIHH', 16, 1, 1, rate, rate * 2, 2, 16)
    header += b'data' + struct.pack('<I', len(data))
    return header + data


def pack_request(count):
    samples = [800] * 4 + [-600] * 4 + [1200, 2400, 2400, 1200]

    def region(lower, upper):
        return {
            'Lower': lower, 'Upper': upper,
            'Start': {'First': lower, 'Last': lower},
            'End': {'First': upper, 'Last': upper},
            'MinPeriod': 4, 'MaxPeriod': 4, 'Fade': 0, 'Context': 2,
        }

    return {
        'WAV': base64.b64encode(mono_wav(8000, samples)).decode(),
        'Regions': [region(0, 4), region(4, 8), region(8, 12)],
        'Count': count, 'MinPeak': 100, 'MaxPeak': 200, 'MaxSeamGap': 0,
    }


def check_pack(s):
    status, _, body = s.call('/v1/pack-example')
    assert status == 200
    example = json.loads(body)
    assert example['Count'] == 2 and len(example['Regions']) == 3
    row = receipt(s.post_pack(example))
    blob = fetch(s, row)
    with zipfile.ZipFile(io.BytesIO(blob)) as z:
        names = set(z.namelist())
        assert names == {'edit.json', 'variant-0.wav', 'variant-1.wav'}
        edit = json.loads(z.read('edit.json'))
        assert edit['schema'] == 'variant-pack/v1' and edit['count'] == 2
        frames = []
        for i in range(2):
            with wave.open(io.BytesIO(z.read(f'variant-{i}.wav'))) as w:
                assert w.getframerate() == 8000 and w.getnchannels() == 1
                raw = struct.unpack(f'<{w.getnframes()}h', w.readframes(w.getnframes()))
                frames.append(raw)
                peak = max(abs(x) for x in raw)
                assert 100 <= peak <= 200
                assert abs(raw[0]) == 100 and abs(raw[-1]) == 100
    regions = {v['region'] for v in edit['variants']}
    assert regions == {0, 2}
    for check in edit['seamChecks']:
        assert check['gap'] == 0
    for i, raw in enumerate(frames):
        for other in frames:
            assert abs(raw[-1] - other[0]) == 0
        note = edit['variants'][i]
        assert 0 < note['gain'] <= 8
        span = note['span']
        assert span['Start'] == note['region'] * 4
        assert span['End'] == span['Start'] + 4
    # Requesting one variant per all three regions must be rejected outright.
    assert s.post_pack(pack_request(3))[0] == 422
    # Unknown fields and wrong media type keep the shared HTTP contract.
    bad = dict(example, bogus=1)
    assert s.post_pack(bad)[0] == 400
    assert s.call('/v1/packs', b'{}')[0] == 415


if __name__ == '__main__':
    main()
