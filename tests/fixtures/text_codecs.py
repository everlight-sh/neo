# What tests/fixtures/text_codecs.neo prints: python3 text_codecs.py
import datetime, hashlib, urllib.parse
def mix(i):
    x = (i + 1) * -7046029254386353131 % 2**64
    return x ^ x >> 29
def moment(i):
    if i < 8000: return (i * 456 - 719162) * 86400000 + (0 if i % 2 == 0 else 86399999)
    return (mix(i) >> 1) % 315537897600000 - 62135596800000
def date(ms):
    t = datetime.datetime(1, 1, 1) + datetime.timedelta(milliseconds=ms + 62135596800000)
    return t.strftime('%s-%%m-%%dT%%H:%%M:%%S.' % str(t.year).zfill(4)) + '%03dZ' % (t.microsecond // 1000)
def letters(i):
    out = []
    for k in range(i % 40):
        r = mix(i * 64 + k) >> 40
        out.append(r >> 8 & 255 if r % 3 == 0 else 97 + (r >> 8) % 26 if r % 3 == 1 else 43 if r % 7 == 0 else 32)
    return bytes(out)
def decimal(i):
    p = 1.0
    for _ in range(i % 19): p *= 10.0
    return float((mix(i) >> 11) % 10**(i // 7 % 15 + 1)) / p
def show(v):
    r = repr(v)
    if v == int(v) and v < 1e16: return str(int(v))
    m, _, e = r.partition('e')
    whole, _, part = m.partition('.')
    e = int(e or 0) + len(whole) - 1
    digits = whole + part
    lead = len(digits) - len(digits.lstrip('0'))
    digits, e = digits[lead:].rstrip('0'), e - lead
    if 0 <= e <= 15: return digits.ljust(e + 1, '0')[:e + 1] + ('.' + digits[e + 1:] if len(digits) > e + 1 else '')
    if -5 <= e < 0: return '0.' + '0' * (-e - 1) + digits
    return digits[0] + ('.' + digits[1:] if len(digits) > 1 else '') + 'e%d' % e
sha = lambda parts: hashlib.sha256(b''.join(parts)).hexdigest()
print('dates', sha(date(moment(i)).encode() for i in range(40000)), 'bad 0')
print('urls', sha((urllib.parse.quote(letters(i), safe='~') + '&' + urllib.parse.quote_plus(letters(i), safe='~') + '\n').encode() for i in range(20000)), 'bad 0')
print('floats', sha((show(decimal(i)) + '\n').encode() for i in range(60000)), 'bad 0')
