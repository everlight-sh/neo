import sys, unicodedata
# The same work with CPython's C implementation (unicodedata.normalize),
# including the UTF-8 decode and encode a byte-oriented caller pays.
data = open(sys.argv[1], 'rb').read()
form = ['NFC', 'NFD', 'NFKC', 'NFKD'][int(sys.argv[2])]
total = 0
for _ in range(int(sys.argv[3])):
    total += len(unicodedata.normalize(form, data.decode('utf-8')).encode('utf-8'))
print(total)
