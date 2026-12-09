import sys, random, unicodedata
# Writes the four benchmark texts (about 1 MB each) into the directory given.
random.seed(7)
words_en = "the quick brown fox jumps over the lazy dog while reading plain text files".split()
words_fr = "déjà élève façon naïve cœur Noël où être garçon señor über Ångström Việt Nam tiếng".split()
def text(words, size):
    out = []; n = 0
    while n < size:
        w = random.choice(words); out.append(w); n += len(w.encode()) + 1
    return ' '.join(out)
d = sys.argv[1]
open(d + '/ascii.txt', 'w').write(text(words_en, 1 << 20))
fr = text(words_fr, 1 << 20)
open(d + '/latin_nfc.txt', 'w').write(unicodedata.normalize('NFC', fr))
open(d + '/latin_nfd.txt', 'w').write(unicodedata.normalize('NFD', fr))
ko = ''.join(chr(random.randrange(0xAC00, 0xD7A4)) if random.random() < 0.85 else ' ' for _ in range(380000))
open(d + '/korean.txt', 'w').write(ko)
