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
                check_stereo(s)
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


import math


def stereo_wav(left, right, rate=8000):
    buf = io.BytesIO()
    with wave.open(buf, 'wb') as w:
        w.setnchannels(2)
        w.setsampwidth(2)
        w.setframerate(rate)
        w.writeframes(b''.join(struct.pack('<hh', a, b) for a, b in zip(left, right)))
    return buf.getvalue()


def splice_frames(frames, start, end, fade):
    out = list(frames[start+fade:end-fade])
    for i in range(fade):
        t = i/(fade-1)
        tail, head = frames[end-fade+i], frames[start+i]
        out.append(tuple((1-t)*tail[c]+t*head[c] for c in range(2)))
    return out


def reference_gains(period, cap):
    # Recompute the stereo master references independently: per-channel
    # loop-mean removal at code scale, then one shared gain.
    rows = [[v*32768 for v in frame] for frame in period]
    for c in range(2):
        mean = sum(frame[c] for frame in rows)/len(rows)
        for frame in rows:
            frame[c] -= mean
    top = max(abs(frame[c]) for frame in rows for c in range(2))
    gain = cap/top if top > cap else 1.0
    return [[snap(frame[c]*gain) for c in range(2)] for frame in rows], gain


def snap(v):
    r = round(v)
    return r if abs(v-r) < 1e-9 else v


def check_stereo(s):
    left = [100, 100, 100, 100, 100, 102, 102, 104]
    right = [199, 199, 199, 199, 200, 200, 200, 204]
    r = {'WAV': base64.b64encode(stereo_wav(left, right)).decode(),
         'Start': {'First': 0, 'Last': 0}, 'End': {'First': 8, 'Last': 8},
         'MinPeriod': 8, 'MaxPeriod': 8, 'Fade': 0, 'Context': 2,
         'PeakCap': 2}
    e, p = unpack(s, r)
    assert e['PeriodFrames'] == 8 and e['OriginFrame'] == 0 and e['Format']['Rate'] == 8000
    assert e['Gain'] == 0.5
    L, R = p[0::2], p[1::2]
    assert sum(L) == 0 and sum(R) == 0
    mono = [a+b for a, b in zip(L, R)]
    assert mono[:4] == [-1]*4
    assert R[7] == 2 and mono[7] in (3, 4)
    assert max(abs(x) for x in p) <= r['PeakCap']
    qc = e['StereoMaster']
    assert qc['PeakCap'] == r['PeakCap'] and list(qc['ChannelSums']) == [0, 0]
    assert qc['MonoMin'] == min(mono) and qc['MonoMax'] == max(mono) and qc['MonoTotal'] == 0
    assert qc['Peak'] == max(abs(x) for x in p)
    refs, gain = reference_gains(splice_frames([(v/32768, w/32768) for v, w in zip(left, right)], 0, 8, 0), r['PeakCap'])
    assert gain == e['Gain']
    check_rounding(refs, L, R, mono)
    # Repeated builds must deliver identical PCM.
    first, second = receipt(s.post(r)), receipt(s.post(r))
    assert first == second
    assert fetch(s, first) == fetch(s, second)
    # A constant-offset recording masters to digital silence.
    r = {'WAV': base64.b64encode(stereo_wav([100]*32, [199]*32)).decode(),
         'Start': {'First': 0, 'Last': 0}, 'End': {'First': 32, 'Last': 32},
         'MinPeriod': 32, 'MaxPeriod': 32, 'Fade': 0, 'Context': 2,
         'PeakCap': 2}
    e, p = unpack(s, r)
    assert e['Gain'] == 1 and set(p) == {0}
    assert list(e['StereoMaster']['ChannelSums']) == [0, 0]
    # A crossfaded build over the demo source follows the same rules.
    r = s.demo()
    r['TargetPeak'] = 0
    r['PeakCap'] = 3000
    e, p = unpack(s, r)
    with wave.open(io.BytesIO(base64.b64decode(r['WAV']))) as w:
        count = w.getnframes()
        src = struct.unpack(f'<{count*2}h', w.readframes(count))
    frames = list(zip((v/32768 for v in src[0::2]), (v/32768 for v in src[1::2])))
    span = e['Selected']['Span']
    period = splice_frames(frames, span['Start'], span['End'], r['Fade'])
    assert len(period) == e['PeriodFrames']
    refs, gain = reference_gains(period, r['PeakCap'])
    assert abs(gain-e['Gain']) <= 1e-12*max(1, abs(gain))
    L, R = p[0::2], p[1::2]
    assert sum(L) == 0 and sum(R) == 0
    assert max(abs(x) for x in p) <= r['PeakCap']
    check_rounding(refs, L, R, [a+b for a, b in zip(L, R)])
    qc = e['StereoMaster']
    assert list(qc['ChannelSums']) == [0, 0] and qc['MonoTotal'] == 0
    # Rejections.
    bad = s.demo()
    bad['TargetPeak'] = 0.5
    bad['PeakCap'] = 2
    assert s.post(bad)[0] == 422
    for cap in (-1, 40000):
        bad = s.demo()
        bad['TargetPeak'] = 0
        bad['PeakCap'] = cap
        assert s.post(bad)[0] == 422
    bad = s.demo()
    bad['TargetPeak'] = 0
    bad['PeakCap'] = 2
    mono8 = io.BytesIO()
    with wave.open(mono8, 'wb') as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(8000)
        w.writeframes(struct.pack('<600h', *([0]*600)))
    bad['WAV'] = base64.b64encode(mono8.getvalue()).decode()
    assert s.post(bad)[0] == 422


def check_rounding(refs, L, R, mono):
    # References recomputed here can differ from the server's by a few
    # float64 ulps (the compiler may fuse the crossfade multiply-adds),
    # so floor/ceil membership is checked with a narrow integer margin.
    for i, (rl, rr) in enumerate(refs):
        assert near_code(L[i], rl)
        assert near_code(R[i], rr)
        total = rl+rr
        m = round(total)
        if abs(total-m) < 1e-6:
            assert mono[i] in (m-1, m, m+1)
        else:
            assert mono[i] in (math.floor(total), math.ceil(total))


def near_code(code, ref):
    k = round(ref)
    if abs(ref-k) < 1e-6:
        return code in (k-1, k, k+1)
    return code in (math.floor(ref), math.ceil(ref))


if __name__ == '__main__':
    main()
