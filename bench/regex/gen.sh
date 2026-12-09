#!/bin/sh
# Writes the benchmark input: LINES synthetic log lines (default 200,000, about 23 MB), the same bytes every time.
# usage: gen.sh OUT [LINES]
awk -v n="${2:-200000}" 'BEGIN {
  split("alice bob carol dave erin frank grace heidi", user, " "); split("INFO INFO INFO DEBUG WARN ERROR INFO FATAL", level, " ");
  split("items users orders carts search login", path, " "); s = 12345;
  for (i = 0; i < n; i++) {
    s = (s * 1103515245 + 12345) % 2147483648; a = s % 8 + 1; b = int(s / 8) % 8 + 1; c = int(s / 64) % 6 + 1; d = int(s / 512);
    printf "2026-%02d-%02d %02d:%02d:%02d %s user=%s%d ip=%d.%d.%d.%d path=/api/v1/%s/%d status=%d ms=%d email=%s.%d@mail%d.example.org note=the quick brown fox jumps over the lazy dog\n",
      d % 12 + 1, d % 28 + 1, d % 24, d % 60, int(d / 60) % 60, level[b], user[a], d % 100, d % 256, int(d / 7) % 256, int(d / 13) % 256, int(d / 29) % 256,
      path[c], d % 100000, (d % 50 == 0) ? 500 : ((d % 9 == 0) ? 404 : 200), d % 2000, user[b], d % 1000, d % 10
  }
}' > "$1"
