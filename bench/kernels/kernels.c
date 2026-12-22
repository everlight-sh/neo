// The C behind compiler/src/native_kernels.neo. bench/kernels/generate.py turns
// clang's LLVM IR for this file into that module; it is not compiled otherwise.
// The int64_t arguments of the neo_native_ functions are addresses, lengths and
// flags that compiler/src/llvm.neo has checked (cg_native).
#include <immintrin.h>
#include <stdint.h>
typedef uint8_t u8;
typedef uint64_t __attribute__((aligned(1),may_alias)) anyword;
typedef uint32_t __attribute__((aligned(1),may_alias)) anyhalf;
// Copies whole words without memcpy, whose declaration a program may already hold.
__attribute__((always_inline)) static inline void words(void*o,const void*p,int64_t n){ for(int64_t i=0;i<n;i++) ((anyword*)o)[i]=((const anyword*)p)[i]; }
#define L(p) _mm_loadu_si128((const __m128i*)(p))
#define S(p,v) _mm_storeu_si128((__m128i*)(p),v)
// state: eight 64-bit words a..h, each below 2^32, as std:sha256 keeps them
__attribute__((target("sha,sse4.1,ssse3"))) void k_sha256(int64_t*st,const uint8_t*d,int64_t n){
 __m128i m=_mm_set_epi64x(0x0c0d0e0f08090a0bLL,0x0405060700010203LL);
 __m128i x=_mm_set_epi32((int)st[0],(int)st[1],(int)st[4],(int)st[5]),y=_mm_set_epi32((int)st[2],(int)st[3],(int)st[6],(int)st[7]);
 while(n-->0){ __m128i x0=x,y0=y,k;
  __m128i w0=_mm_shuffle_epi8(L(d),m),w1=_mm_shuffle_epi8(L(d+16),m),w2=_mm_shuffle_epi8(L(d+32),m),w3=_mm_shuffle_epi8(L(d+48),m);
  k=_mm_add_epi32(w0,_mm_set_epi32(0xe9b5dba5,0xb5c0fbcf,0x71374491,0x428a2f98)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  k=_mm_add_epi32(w1,_mm_set_epi32(0xab1c5ed5,0x923f82a4,0x59f111f1,0x3956c25b)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  k=_mm_add_epi32(w2,_mm_set_epi32(0x550c7dc3,0x243185be,0x12835b01,0xd807aa98)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  k=_mm_add_epi32(w3,_mm_set_epi32(0xc19bf174,0x9bdc06a7,0x80deb1fe,0x72be5d74)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w0=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w0,w1),_mm_alignr_epi8(w3,w2,4)),w3);
  k=_mm_add_epi32(w0,_mm_set_epi32(0x240ca1cc,0xfc19dc6,0xefbe4786,0xe49b69c1)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w1=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w1,w2),_mm_alignr_epi8(w0,w3,4)),w0);
  k=_mm_add_epi32(w1,_mm_set_epi32(0x76f988da,0x5cb0a9dc,0x4a7484aa,0x2de92c6f)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w2=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w2,w3),_mm_alignr_epi8(w1,w0,4)),w1);
  k=_mm_add_epi32(w2,_mm_set_epi32(0xbf597fc7,0xb00327c8,0xa831c66d,0x983e5152)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w3=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w3,w0),_mm_alignr_epi8(w2,w1,4)),w2);
  k=_mm_add_epi32(w3,_mm_set_epi32(0x14292967,0x6ca6351,0xd5a79147,0xc6e00bf3)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w0=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w0,w1),_mm_alignr_epi8(w3,w2,4)),w3);
  k=_mm_add_epi32(w0,_mm_set_epi32(0x53380d13,0x4d2c6dfc,0x2e1b2138,0x27b70a85)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w1=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w1,w2),_mm_alignr_epi8(w0,w3,4)),w0);
  k=_mm_add_epi32(w1,_mm_set_epi32(0x92722c85,0x81c2c92e,0x766a0abb,0x650a7354)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w2=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w2,w3),_mm_alignr_epi8(w1,w0,4)),w1);
  k=_mm_add_epi32(w2,_mm_set_epi32(0xc76c51a3,0xc24b8b70,0xa81a664b,0xa2bfe8a1)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w3=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w3,w0),_mm_alignr_epi8(w2,w1,4)),w2);
  k=_mm_add_epi32(w3,_mm_set_epi32(0x106aa070,0xf40e3585,0xd6990624,0xd192e819)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w0=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w0,w1),_mm_alignr_epi8(w3,w2,4)),w3);
  k=_mm_add_epi32(w0,_mm_set_epi32(0x34b0bcb5,0x2748774c,0x1e376c08,0x19a4c116)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w1=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w1,w2),_mm_alignr_epi8(w0,w3,4)),w0);
  k=_mm_add_epi32(w1,_mm_set_epi32(0x682e6ff3,0x5b9cca4f,0x4ed8aa4a,0x391c0cb3)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w2=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w2,w3),_mm_alignr_epi8(w1,w0,4)),w1);
  k=_mm_add_epi32(w2,_mm_set_epi32(0x8cc70208,0x84c87814,0x78a5636f,0x748f82ee)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  w3=_mm_sha256msg2_epu32(_mm_add_epi32(_mm_sha256msg1_epu32(w3,w0),_mm_alignr_epi8(w2,w1,4)),w2);
  k=_mm_add_epi32(w3,_mm_set_epi32(0xc67178f2,0xbef9a3f7,0xa4506ceb,0x90befffa)); y=_mm_sha256rnds2_epu32(y,x,k); x=_mm_sha256rnds2_epu32(x,y,_mm_shuffle_epi32(k,14));
  x=_mm_add_epi32(x,x0); y=_mm_add_epi32(y,y0); d+=64; }
 st[0]=(uint32_t)_mm_extract_epi32(x,3); st[1]=(uint32_t)_mm_extract_epi32(x,2); st[4]=(uint32_t)_mm_extract_epi32(x,1); st[5]=(uint32_t)_mm_extract_epi32(x,0);
 st[2]=(uint32_t)_mm_extract_epi32(y,3); st[3]=(uint32_t)_mm_extract_epi32(y,2); st[6]=(uint32_t)_mm_extract_epi32(y,1); st[7]=(uint32_t)_mm_extract_epi32(y,0); }
__attribute__((target("sha,sse4.1,ssse3"))) void k_sha1(int64_t*st,const uint8_t*d,int64_t n){
 __m128i m=_mm_set_epi64x(0x0001020304050607LL,0x08090a0b0c0d0e0fLL);
 __m128i x=_mm_set_epi32((int)st[0],(int)st[1],(int)st[2],(int)st[3]),e=_mm_set_epi32((int)st[4],0,0,0);
 while(n-->0){ __m128i x0=x,e0=e,t;
  __m128i w0=_mm_shuffle_epi8(L(d),m),w1=_mm_shuffle_epi8(L(d+16),m),w2=_mm_shuffle_epi8(L(d+32),m),w3=_mm_shuffle_epi8(L(d+48),m);
  t=x; e=_mm_add_epi32(e,w0); x=_mm_sha1rnds4_epu32(x,e,0); e=t;
  t=x; e=_mm_sha1nexte_epu32(e,w1); x=_mm_sha1rnds4_epu32(x,e,0); e=t;
  t=x; e=_mm_sha1nexte_epu32(e,w2); x=_mm_sha1rnds4_epu32(x,e,0); e=t;
  t=x; e=_mm_sha1nexte_epu32(e,w3); x=_mm_sha1rnds4_epu32(x,e,0); e=t;
  w0=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w0,w1),w2),w3);
  t=x; e=_mm_sha1nexte_epu32(e,w0); x=_mm_sha1rnds4_epu32(x,e,0); e=t;
  w1=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w1,w2),w3),w0);
  t=x; e=_mm_sha1nexte_epu32(e,w1); x=_mm_sha1rnds4_epu32(x,e,1); e=t;
  w2=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w2,w3),w0),w1);
  t=x; e=_mm_sha1nexte_epu32(e,w2); x=_mm_sha1rnds4_epu32(x,e,1); e=t;
  w3=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w3,w0),w1),w2);
  t=x; e=_mm_sha1nexte_epu32(e,w3); x=_mm_sha1rnds4_epu32(x,e,1); e=t;
  w0=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w0,w1),w2),w3);
  t=x; e=_mm_sha1nexte_epu32(e,w0); x=_mm_sha1rnds4_epu32(x,e,1); e=t;
  w1=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w1,w2),w3),w0);
  t=x; e=_mm_sha1nexte_epu32(e,w1); x=_mm_sha1rnds4_epu32(x,e,1); e=t;
  w2=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w2,w3),w0),w1);
  t=x; e=_mm_sha1nexte_epu32(e,w2); x=_mm_sha1rnds4_epu32(x,e,2); e=t;
  w3=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w3,w0),w1),w2);
  t=x; e=_mm_sha1nexte_epu32(e,w3); x=_mm_sha1rnds4_epu32(x,e,2); e=t;
  w0=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w0,w1),w2),w3);
  t=x; e=_mm_sha1nexte_epu32(e,w0); x=_mm_sha1rnds4_epu32(x,e,2); e=t;
  w1=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w1,w2),w3),w0);
  t=x; e=_mm_sha1nexte_epu32(e,w1); x=_mm_sha1rnds4_epu32(x,e,2); e=t;
  w2=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w2,w3),w0),w1);
  t=x; e=_mm_sha1nexte_epu32(e,w2); x=_mm_sha1rnds4_epu32(x,e,2); e=t;
  w3=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w3,w0),w1),w2);
  t=x; e=_mm_sha1nexte_epu32(e,w3); x=_mm_sha1rnds4_epu32(x,e,3); e=t;
  w0=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w0,w1),w2),w3);
  t=x; e=_mm_sha1nexte_epu32(e,w0); x=_mm_sha1rnds4_epu32(x,e,3); e=t;
  w1=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w1,w2),w3),w0);
  t=x; e=_mm_sha1nexte_epu32(e,w1); x=_mm_sha1rnds4_epu32(x,e,3); e=t;
  w2=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w2,w3),w0),w1);
  t=x; e=_mm_sha1nexte_epu32(e,w2); x=_mm_sha1rnds4_epu32(x,e,3); e=t;
  w3=_mm_sha1msg2_epu32(_mm_xor_si128(_mm_sha1msg1_epu32(w3,w0),w1),w2);
  t=x; e=_mm_sha1nexte_epu32(e,w3); x=_mm_sha1rnds4_epu32(x,e,3); e=t;
  e=_mm_sha1nexte_epu32(e,e0); x=_mm_add_epi32(x,x0); d+=64; }
 st[0]=(uint32_t)_mm_extract_epi32(x,3); st[1]=(uint32_t)_mm_extract_epi32(x,2); st[2]=(uint32_t)_mm_extract_epi32(x,1); st[3]=(uint32_t)_mm_extract_epi32(x,0); st[4]=(uint32_t)_mm_extract_epi32(e,3); }
// CRC-32 (reflected, 0xedb88320) of n>=64 bytes, n a multiple of 16; crc before and after inversion is the caller's
#define F(a,k,b) _mm_xor_si128(_mm_xor_si128(_mm_clmulepi64_si128(a,k,0),_mm_clmulepi64_si128(a,k,17)),b)
__attribute__((target("pclmul,sse4.1"))) int64_t k_crc32(int64_t crc,const uint8_t*d,int64_t n){
 __m128i k1=_mm_set_epi64x(0x01c6e41596LL,0x0154442bd4LL),k3=_mm_set_epi64x(0x00ccaa009eLL,0x01751997d0LL);
 __m128i a=_mm_xor_si128(L(d),_mm_cvtsi32_si128((int)crc)),b=L(d+16),c=L(d+32),e=L(d+48); d+=64;n-=64;
 while(n>=64){ a=F(a,k1,L(d)); b=F(b,k1,L(d+16)); c=F(c,k1,L(d+32)); e=F(e,k1,L(d+48)); d+=64;n-=64; }
 a=F(a,k3,b); a=F(a,k3,c); a=F(a,k3,e);
 while(n>=16){ a=F(a,k3,L(d)); d+=16;n-=16; }
 __m128i mask=_mm_setr_epi32(-1,0,-1,0);
 a=_mm_xor_si128(_mm_srli_si128(a,8),_mm_clmulepi64_si128(a,k3,16));
 a=_mm_xor_si128(_mm_srli_si128(a,4),_mm_clmulepi64_si128(_mm_and_si128(a,mask),_mm_set_epi64x(0,0x0163cd6124LL),0));
 __m128i p=_mm_set_epi64x(0x01f7011641LL,0x01db710641LL),t=_mm_clmulepi64_si128(_mm_and_si128(a,mask),p,16);
 t=_mm_clmulepi64_si128(_mm_and_si128(t,mask),p,0); return (uint32_t)_mm_extract_epi32(_mm_xor_si128(a,t),1); }
// Base64 (after Mula and Lemire): bytes read; 32 characters out for 24 in while 28 can be read. url: '-' and '_'
__attribute__((target("avx2"))) int64_t k_base64_encode(const uint8_t*s,int64_t n,uint8_t*o,int64_t url){
 int64_t i=0; __m256i sh=_mm256_setr_epi8(1,0,2,1,4,3,5,4,7,6,8,7,10,9,11,10,1,0,2,1,4,3,5,4,7,6,8,7,10,9,11,10);
 __m128i t=_mm_setr_epi8(71,-4,-4,-4,-4,-4,-4,-4,-4,-4,-4,url?-17:-19,url?32:-16,65,0,0); __m256i lut=_mm256_broadcastsi128_si256(t);
 for(;i+28<=n;i+=24,o+=32){ __m256i v=_mm256_inserti128_si256(_mm256_castsi128_si256(L(s+i)),L(s+i+12),1); v=_mm256_shuffle_epi8(v,sh);
  __m256i a=_mm256_mulhi_epu16(_mm256_and_si256(v,_mm256_set1_epi32(0x0fc0fc00)),_mm256_set1_epi32(0x04000040));
  __m256i b=_mm256_mullo_epi16(_mm256_and_si256(v,_mm256_set1_epi32(0x003f03f0)),_mm256_set1_epi32(0x01000010)); v=_mm256_or_si256(a,b);
  __m256i r=_mm256_subs_epu8(v,_mm256_set1_epi8(51)); r=_mm256_or_si256(r,_mm256_and_si256(_mm256_cmpgt_epi8(_mm256_set1_epi8(26),v),_mm256_set1_epi8(13)));
  _mm256_storeu_si256((__m256i*)o,_mm256_add_epi8(v,_mm256_shuffle_epi8(lut,r))); }
 return i; }
// Characters read, all valid; 24 bytes out for 32 in, and 32 bytes of room are needed at o
__attribute__((target("avx2"))) int64_t k_base64_decode(const uint8_t*s,int64_t n,uint8_t*o,int64_t room,int64_t url){
 int64_t i=0; __m256i lower=_mm256_set1_epi8(0x20);
 __m256i c62=_mm256_set1_epi8(url?'-':'+'),c63=_mm256_set1_epi8(url?'_':'/');
 for(;i+32<=n&&room>=32;i+=32,o+=24,room-=24){ __m256i v=_mm256_loadu_si256((const __m256i*)(s+i));
#define R(lo,hi) _mm256_and_si256(_mm256_cmpgt_epi8(v,_mm256_set1_epi8((lo)-1)),_mm256_cmpgt_epi8(_mm256_set1_epi8((hi)+1),v))
  __m256i A=R('A','Z'),B=R('a','z'),C=R('0','9'),D=_mm256_cmpeq_epi8(v,c62),E=_mm256_cmpeq_epi8(v,c63);
  if(_mm256_movemask_epi8(_mm256_or_si256(_mm256_or_si256(_mm256_or_si256(A,B),C),_mm256_or_si256(D,E)))!=-1) break;
  __m256i f=_mm256_or_si256(_mm256_or_si256(_mm256_and_si256(A,_mm256_set1_epi8(-65)),_mm256_and_si256(B,_mm256_set1_epi8(-71))),
   _mm256_or_si256(_mm256_and_si256(C,_mm256_set1_epi8(4)),_mm256_or_si256(_mm256_and_si256(D,_mm256_set1_epi8(url?17:19)),_mm256_and_si256(E,_mm256_set1_epi8(url?-32:16)))));
  v=_mm256_add_epi8(v,f); v=_mm256_maddubs_epi16(v,_mm256_set1_epi32(0x01400140)); v=_mm256_madd_epi16(v,_mm256_set1_epi32(0x00011000));
  v=_mm256_shuffle_epi8(v,_mm256_setr_epi8(2,1,0,6,5,4,10,9,8,14,13,12,-1,-1,-1,-1,2,1,0,6,5,4,10,9,8,14,13,12,-1,-1,-1,-1));
  v=_mm256_permutevar8x32_epi32(v,_mm256_setr_epi32(0,1,2,4,5,6,7,7)); _mm256_storeu_si256((__m256i*)o,v); }
 return i; }
static const uint64_t K512[80] __attribute__((aligned(32)))={0x428a2f98d728ae22ull,0x7137449123ef65cdull,0xb5c0fbcfec4d3b2full,0xe9b5dba58189dbbcull,0x3956c25bf348b538ull,0x59f111f1b605d019ull,0x923f82a4af194f9bull,0xab1c5ed5da6d8118ull,0xd807aa98a3030242ull,0x12835b0145706fbeull,0x243185be4ee4b28cull,0x550c7dc3d5ffb4e2ull,0x72be5d74f27b896full,0x80deb1fe3b1696b1ull,0x9bdc06a725c71235ull,0xc19bf174cf692694ull,0xe49b69c19ef14ad2ull,0xefbe4786384f25e3ull,0xfc19dc68b8cd5b5ull,0x240ca1cc77ac9c65ull,0x2de92c6f592b0275ull,0x4a7484aa6ea6e483ull,0x5cb0a9dcbd41fbd4ull,0x76f988da831153b5ull,0x983e5152ee66dfabull,0xa831c66d2db43210ull,0xb00327c898fb213full,0xbf597fc7beef0ee4ull,0xc6e00bf33da88fc2ull,0xd5a79147930aa725ull,0x6ca6351e003826full,0x142929670a0e6e70ull,0x27b70a8546d22ffcull,0x2e1b21385c26c926ull,0x4d2c6dfc5ac42aedull,0x53380d139d95b3dfull,0x650a73548baf63deull,0x766a0abb3c77b2a8ull,0x81c2c92e47edaee6ull,0x92722c851482353bull,0xa2bfe8a14cf10364ull,0xa81a664bbc423001ull,0xc24b8b70d0f89791ull,0xc76c51a30654be30ull,0xd192e819d6ef5218ull,0xd69906245565a910ull,0xf40e35855771202aull,0x106aa07032bbd1b8ull,0x19a4c116b8d2d0c8ull,0x1e376c085141ab53ull,0x2748774cdf8eeb99ull,0x34b0bcb5e19b48a8ull,0x391c0cb3c5c95a63ull,0x4ed8aa4ae3418acbull,0x5b9cca4f7763e373ull,0x682e6ff3d6b2b8a3ull,0x748f82ee5defb2fcull,0x78a5636f43172f60ull,0x84c87814a1f0ab72ull,0x8cc702081a6439ecull,0x90befffa23631e28ull,0xa4506cebde82bde9ull,0xbef9a3f7b2c67915ull,0xc67178f2e372532bull,0xca273eceea26619cull,0xd186b8c721c0c207ull,0xeada7dd6cde0eb1eull,0xf57d4f7fee6ed178ull,0x6f067aa72176fbaull,0xa637dc5a2c898a6ull,0x113f9804bef90daeull,0x1b710b35131c471bull,0x28db77f523047d84ull,0x32caab7b40c72493ull,0x3c9ebe0a15c9bebcull,0x431d67c49c100d4cull,0x4cc5d4becb3e42b6ull,0x597f299cfc657e2aull,0x5fcb6fab3ad6faecull,0x6c44198c4a475817ull};
#define R(x,n) ((x)>>(n)|(x)<<(64-(n)))
// AVX2 schedule, scalar rounds with rorx
#define VR(x,n) _mm256_or_si256(_mm256_srli_epi64(x,n),_mm256_slli_epi64(x,64-(n)))
#undef B
#define B(x) __asm__("":"+r"(x))
#define RND(a,b,c,d,e,f,g,h,k) { h+=(k); B(h); uint64_t c1=(e&f),c2=(~e&g); h+=c2; B(h); h+=c1; B(h); uint64_t s1=R(e,14)^R(e,18)^R(e,41); h+=s1; B(h); d+=h; B(d); uint64_t ab=a^b; bc&=ab; bc^=b; h+=bc; B(h); h+=(R(a,28)^R(a,34)^R(a,39)); B(h); bc=ab; }
__attribute__((target("avx2,bmi,bmi2"),noinline)) static void k_sha512(int64_t*s,const uint8_t*p,int64_t n){
 __m256i sw=_mm256_setr_epi8(7,6,5,4,3,2,1,0,15,14,13,12,11,10,9,8,7,6,5,4,3,2,1,0,15,14,13,12,11,10,9,8);
 uint64_t a=s[0],b=s[1],c=s[2],d=s[3],e=s[4],f=s[5],g=s[6],h=s[7]; uint64_t w[160] __attribute__((aligned(32)));
 while(n>0){ const uint8_t*q=n>1?p+128:p; __m256i x[8]; int two=n>1; uint64_t bc=b^c;
  for(int i=0;i<8;i++) x[i]=_mm256_shuffle_epi8(_mm256_inserti128_si256(_mm256_castsi128_si256(_mm_loadu_si128((const __m128i*)(p+16*i))),_mm_loadu_si128((const __m128i*)(q+16*i)),1),sw);
  uint64_t*o=w;
#define KK(r) _mm256_broadcastsi128_si256(_mm_loadu_si128((const __m128i*)(K512+(r))))
#define SCH(i) { __m256i w1=_mm256_alignr_epi8(x[(i+1)&7],x[i],8),w9=_mm256_alignr_epi8(x[(i+5)&7],x[(i+4)&7],8),y=x[(i+7)&7]; \
   __m256i s0=_mm256_xor_si256(_mm256_xor_si256(VR(w1,1),VR(w1,8)),_mm256_srli_epi64(w1,7)),s1=_mm256_xor_si256(_mm256_xor_si256(VR(y,19),VR(y,61)),_mm256_srli_epi64(y,6)); \
   x[i]=_mm256_add_epi64(_mm256_add_epi64(x[i],w9),_mm256_add_epi64(s0,s1)); }
#define ST(r,i) _mm256_store_si256((__m256i*)(w+2*(r)),_mm256_add_epi64(x[i],KK(r)));
#define W(t) w[((t)&~1)*2+((t)&1)]
#define R2(t,a,b,c,d,e,f,g,h) RND(a,b,c,d,e,f,g,h,W(t)) RND(h,a,b,c,d,e,f,g,W(t+1))
#define R16(t,X) X(0) ST(t,0) R2(t,a,b,c,d,e,f,g,h) X(1) ST(t+2,1) R2(t+2,g,h,a,b,c,d,e,f) X(2) ST(t+4,2) R2(t+4,e,f,g,h,a,b,c,d) X(3) ST(t+6,3) R2(t+6,c,d,e,f,g,h,a,b) \
   X(4) ST(t+8,4) R2(t+8,a,b,c,d,e,f,g,h) X(5) ST(t+10,5) R2(t+10,g,h,a,b,c,d,e,f) X(6) ST(t+12,6) R2(t+12,e,f,g,h,a,b,c,d) X(7) ST(t+14,7) R2(t+14,c,d,e,f,g,h,a,b)
#define NO(i)
  R16(0,NO) for(int t=16;t<80;t+=16){ R16(t,SCH) }
  a=s[0]+=a; b=s[1]+=b; c=s[2]+=c; d=s[3]+=d; e=s[4]+=e; f=s[5]+=f; g=s[6]+=g; h=s[7]+=h;
  if(!two) break; bc=b^c;
#undef W
#define W(t) w[((t)&~1)*2+((t)&1)+2]
#define RR(t) R2(t,a,b,c,d,e,f,g,h) R2(t+2,g,h,a,b,c,d,e,f) R2(t+4,e,f,g,h,a,b,c,d) R2(t+6,c,d,e,f,g,h,a,b)
  for(int t=0;t<80;t+=8){ RR(t) }
  a=s[0]+=a; b=s[1]+=b; c=s[2]+=c; d=s[3]+=d; e=s[4]+=e; f=s[5]+=f; g=s[6]+=g; h=s[7]+=h; p+=256; n-=2; } }
#define ROL(x,n) ((x)<<(n)|(x)>>(32-(n)))
__attribute__((noinline)) static void k_md5(int64_t*s,const uint8_t*p,int64_t n){ uint32_t a=(uint32_t)s[0],b=(uint32_t)s[1],c=(uint32_t)s[2],d=(uint32_t)s[3]; while(n-->0){ uint32_t w[16]; for(int i=0;i<16;i++) w[i]=((const anyhalf*)p)[i]; uint32_t a0=a,b0=b,c0=c,d0=d;
 a+=w[0]+0xd76aa478u; B(a); a+=(d^(b&(c^d))); a=ROL(a,7)+b;
 d+=w[1]+0xe8c7b756u; B(d); d+=(c^(a&(b^c))); d=ROL(d,12)+a;
 c+=w[2]+0x242070dbu; B(c); c+=(b^(d&(a^b))); c=ROL(c,17)+d;
 b+=w[3]+0xc1bdceeeu; B(b); b+=(a^(c&(d^a))); b=ROL(b,22)+c;
 a+=w[4]+0xf57c0fafu; B(a); a+=(d^(b&(c^d))); a=ROL(a,7)+b;
 d+=w[5]+0x4787c62au; B(d); d+=(c^(a&(b^c))); d=ROL(d,12)+a;
 c+=w[6]+0xa8304613u; B(c); c+=(b^(d&(a^b))); c=ROL(c,17)+d;
 b+=w[7]+0xfd469501u; B(b); b+=(a^(c&(d^a))); b=ROL(b,22)+c;
 a+=w[8]+0x698098d8u; B(a); a+=(d^(b&(c^d))); a=ROL(a,7)+b;
 d+=w[9]+0x8b44f7afu; B(d); d+=(c^(a&(b^c))); d=ROL(d,12)+a;
 c+=w[10]+0xffff5bb1u; B(c); c+=(b^(d&(a^b))); c=ROL(c,17)+d;
 b+=w[11]+0x895cd7beu; B(b); b+=(a^(c&(d^a))); b=ROL(b,22)+c;
 a+=w[12]+0x6b901122u; B(a); a+=(d^(b&(c^d))); a=ROL(a,7)+b;
 d+=w[13]+0xfd987193u; B(d); d+=(c^(a&(b^c))); d=ROL(d,12)+a;
 c+=w[14]+0xa679438eu; B(c); c+=(b^(d&(a^b))); c=ROL(c,17)+d;
 b+=w[15]+0x49b40821u; B(b); b+=(a^(c&(d^a))); b=ROL(b,22)+c;
 a+=w[1]+0xf61e2562u; B(a); a+=(~d&c); B(a); a+=(d&b); a=ROL(a,5)+b;
 d+=w[6]+0xc040b340u; B(d); d+=(~c&b); B(d); d+=(c&a); d=ROL(d,9)+a;
 c+=w[11]+0x265e5a51u; B(c); c+=(~b&a); B(c); c+=(b&d); c=ROL(c,14)+d;
 b+=w[0]+0xe9b6c7aau; B(b); b+=(~a&d); B(b); b+=(a&c); b=ROL(b,20)+c;
 a+=w[5]+0xd62f105du; B(a); a+=(~d&c); B(a); a+=(d&b); a=ROL(a,5)+b;
 d+=w[10]+0x2441453u; B(d); d+=(~c&b); B(d); d+=(c&a); d=ROL(d,9)+a;
 c+=w[15]+0xd8a1e681u; B(c); c+=(~b&a); B(c); c+=(b&d); c=ROL(c,14)+d;
 b+=w[4]+0xe7d3fbc8u; B(b); b+=(~a&d); B(b); b+=(a&c); b=ROL(b,20)+c;
 a+=w[9]+0x21e1cde6u; B(a); a+=(~d&c); B(a); a+=(d&b); a=ROL(a,5)+b;
 d+=w[14]+0xc33707d6u; B(d); d+=(~c&b); B(d); d+=(c&a); d=ROL(d,9)+a;
 c+=w[3]+0xf4d50d87u; B(c); c+=(~b&a); B(c); c+=(b&d); c=ROL(c,14)+d;
 b+=w[8]+0x455a14edu; B(b); b+=(~a&d); B(b); b+=(a&c); b=ROL(b,20)+c;
 a+=w[13]+0xa9e3e905u; B(a); a+=(~d&c); B(a); a+=(d&b); a=ROL(a,5)+b;
 d+=w[2]+0xfcefa3f8u; B(d); d+=(~c&b); B(d); d+=(c&a); d=ROL(d,9)+a;
 c+=w[7]+0x676f02d9u; B(c); c+=(~b&a); B(c); c+=(b&d); c=ROL(c,14)+d;
 b+=w[12]+0x8d2a4c8au; B(b); b+=(~a&d); B(b); b+=(a&c); b=ROL(b,20)+c;
 a+=w[5]+0xfffa3942u; B(a); a+=(b^c^d); a=ROL(a,4)+b;
 d+=w[8]+0x8771f681u; B(d); d+=(a^b^c); d=ROL(d,11)+a;
 c+=w[11]+0x6d9d6122u; B(c); c+=(d^a^b); c=ROL(c,16)+d;
 b+=w[14]+0xfde5380cu; B(b); b+=(c^d^a); b=ROL(b,23)+c;
 a+=w[1]+0xa4beea44u; B(a); a+=(b^c^d); a=ROL(a,4)+b;
 d+=w[4]+0x4bdecfa9u; B(d); d+=(a^b^c); d=ROL(d,11)+a;
 c+=w[7]+0xf6bb4b60u; B(c); c+=(d^a^b); c=ROL(c,16)+d;
 b+=w[10]+0xbebfbc70u; B(b); b+=(c^d^a); b=ROL(b,23)+c;
 a+=w[13]+0x289b7ec6u; B(a); a+=(b^c^d); a=ROL(a,4)+b;
 d+=w[0]+0xeaa127fau; B(d); d+=(a^b^c); d=ROL(d,11)+a;
 c+=w[3]+0xd4ef3085u; B(c); c+=(d^a^b); c=ROL(c,16)+d;
 b+=w[6]+0x4881d05u; B(b); b+=(c^d^a); b=ROL(b,23)+c;
 a+=w[9]+0xd9d4d039u; B(a); a+=(b^c^d); a=ROL(a,4)+b;
 d+=w[12]+0xe6db99e5u; B(d); d+=(a^b^c); d=ROL(d,11)+a;
 c+=w[15]+0x1fa27cf8u; B(c); c+=(d^a^b); c=ROL(c,16)+d;
 b+=w[2]+0xc4ac5665u; B(b); b+=(c^d^a); b=ROL(b,23)+c;
 a+=w[0]+0xf4292244u; B(a); a+=(c^(b|~d)); a=ROL(a,6)+b;
 d+=w[7]+0x432aff97u; B(d); d+=(b^(a|~c)); d=ROL(d,10)+a;
 c+=w[14]+0xab9423a7u; B(c); c+=(a^(d|~b)); c=ROL(c,15)+d;
 b+=w[5]+0xfc93a039u; B(b); b+=(d^(c|~a)); b=ROL(b,21)+c;
 a+=w[12]+0x655b59c3u; B(a); a+=(c^(b|~d)); a=ROL(a,6)+b;
 d+=w[3]+0x8f0ccc92u; B(d); d+=(b^(a|~c)); d=ROL(d,10)+a;
 c+=w[10]+0xffeff47du; B(c); c+=(a^(d|~b)); c=ROL(c,15)+d;
 b+=w[1]+0x85845dd1u; B(b); b+=(d^(c|~a)); b=ROL(b,21)+c;
 a+=w[8]+0x6fa87e4fu; B(a); a+=(c^(b|~d)); a=ROL(a,6)+b;
 d+=w[15]+0xfe2ce6e0u; B(d); d+=(b^(a|~c)); d=ROL(d,10)+a;
 c+=w[6]+0xa3014314u; B(c); c+=(a^(d|~b)); c=ROL(c,15)+d;
 b+=w[13]+0x4e0811a1u; B(b); b+=(d^(c|~a)); b=ROL(b,21)+c;
 a+=w[4]+0xf7537e82u; B(a); a+=(c^(b|~d)); a=ROL(a,6)+b;
 d+=w[11]+0xbd3af235u; B(d); d+=(b^(a|~c)); d=ROL(d,10)+a;
 c+=w[2]+0x2ad7d2bbu; B(c); c+=(a^(d|~b)); c=ROL(c,15)+d;
 b+=w[9]+0xeb86d391u; B(b); b+=(d^(c|~a)); b=ROL(b,21)+c;
 a+=a0;b+=b0;c+=c0;d+=d0;p+=64;} s[0]=a;s[1]=b;s[2]=c;s[3]=d; }

// P-256 for std:p256 on processors with BMI2, ADX and AVX2. Coordinates are
// Jacobian, values Montgomery form, little-endian words, always below p.
#include "p256asm.h"
typedef uint64_t u64; typedef u64 fe[4]; typedef struct { fe x,y,z; } pt; typedef struct { fe x,y; } af;
#define PF __attribute__((target("bmi2,adx,avx2")))
static const fe ONE={1,0xffffffff00000000ull,0xffffffffffffffffull,0xfffffffeull};
__attribute__((always_inline)) static inline void fsel(u64*o,const u64*a,const u64*b,u64 m){ for(int i=0;i<4;i++) o[i]=(a[i]&~m)|(b[i]&m); }
__attribute__((noinline)) static void fadd(u64*o,const u64*a,const u64*b){ __asm__ volatile("mov (%1),%%rax\nmov 8(%1),%%rcx\nmov 16(%1),%%r8\nmov 24(%1),%%r9\nxor %%edx,%%edx\nadd (%2),%%rax\nadc 8(%2),%%rcx\nadc 16(%2),%%r8\nadc 24(%2),%%r9\nadc $0,%%rdx\nmov %%rax,%%r10\nmov %%rcx,%%r11\nmov %%r8,%%rsi\nmov %%r9,%%rdi\nsub $-1,%%rax\nsbb %3,%%rcx\nsbb $0,%%r8\nsbb %4,%%r9\nsbb $0,%%rdx\ncmovc %%r10,%%rax\ncmovc %%r11,%%rcx\ncmovc %%rsi,%%r8\ncmovc %%rdi,%%r9\nmov %%rax,(%0)\nmov %%rcx,8(%0)\nmov %%r8,16(%0)\nmov %%r9,24(%0)"::"r"(o),"r"(a),"r"(b),"m"(NP1),"m"(NP3):"rax","rcx","rdx","r8","r9","r10","r11","rsi","rdi","cc","memory"); }
__attribute__((noinline)) static void fsub(u64*o,const u64*a,const u64*b){ __asm__ volatile("mov (%1),%%rax\nmov 8(%1),%%rcx\nmov 16(%1),%%r8\nmov 24(%1),%%r9\nsub (%2),%%rax\nsbb 8(%2),%%rcx\nsbb 16(%2),%%r8\nsbb 24(%2),%%r9\nsbb %%rdx,%%rdx\nmov %3,%%r10\nand %%rdx,%%r10\nmov %4,%%r11\nand %%rdx,%%r11\nadd %%rdx,%%rax\nadc %%r10,%%rcx\nadc $0,%%r8\nadc %%r11,%%r9\nmov %%rax,(%0)\nmov %%rcx,8(%0)\nmov %%r8,16(%0)\nmov %%r9,24(%0)"::"r"(o),"r"(a),"r"(b),"m"(NP1),"m"(NP3):"rax","rcx","rdx","r8","r9","r10","r11","cc","memory"); }
__attribute__((always_inline)) static inline u64 fzero(const u64*a){ return (a[0]|a[1]|a[2]|a[3])==0; }
__attribute__((always_inline)) static inline u64 fzmask(const u64*a){ u64 x=a[0]|a[1]|a[2]|a[3]; return ((x|(0-x))>>63)-1; }
// 2p; infinity (z=0) stays infinity
__attribute__((noinline)) static void pdbl(pt*o,const pt*a){ fe d,g,b,al,t,u,b4,x,z;
 asqr(d,a->z); asqr(g,a->y); amul(b,a->x,g); fsub(t,a->x,d); fadd(u,a->x,d); amul(al,t,u); fadd(t,al,al); fadd(al,t,al);
 fadd(t,b,b); fadd(b4,t,t); fadd(t,b4,b4); asqr(x,al); fsub(x,x,t);
 fadd(u,a->y,a->z); asqr(z,u); fsub(z,z,g); fsub(z,z,d);
 asqr(g,g); fadd(g,g,g); fadd(g,g,g); fadd(g,g,g); fsub(t,b4,x); amul(t,al,t); fsub(o->y,t,g); for(int i=0;i<4;i++){o->x[i]=x[i];o->z[i]=z[i];} }
// a+b for affine b; flag 1: masks for a or b absent, a!=+-b (secret scalars). flag 0: public, complete.
__attribute__((noinline)) static void pmad(pt*o,const pt*a,const af*b,u64 present){ fe zz,u2,s2,h,r,hh,hhh,v,x,y,z,t;
 asqr(zz,a->z); amul(u2,b->x,zz); amul(t,b->y,a->z); amul(s2,t,zz); fsub(h,u2,a->x); fsub(r,s2,a->y);
 asqr(hh,h); amul(hhh,h,hh); amul(v,a->x,hh); asqr(x,r); fsub(x,x,hhh); fadd(t,v,v); fsub(x,x,t);
 fsub(t,v,x); amul(y,r,t); amul(t,a->y,hhh); fsub(y,y,t); amul(z,h,a->z);
 u64 first=fzmask(a->z); fsel(x,x,b->x,first); fsel(y,y,b->y,first); fsel(z,z,ONE,first);
 fsel(o->x,a->x,x,present); fsel(o->y,a->y,y,present); fsel(o->z,a->z,z,present); }
__attribute__((noinline)) static void padd(pt*o,const pt*a,const pt*b,int public){ fe z1,z2,u1,u2,s1,s2,h,r,hh,hhh,v,x,y,z,t;
 asqr(z1,a->z); asqr(z2,b->z); amul(u1,a->x,z2); amul(u2,b->x,z1); amul(t,a->y,b->z); amul(s1,t,z2); amul(t,b->y,a->z); amul(s2,t,z1);
 fsub(h,u2,u1); fsub(r,s2,s1);
 if(public&&fzero(h)&&!fzero(a->z)&&!fzero(b->z)){ if(fzero(r)) pdbl(o,a); else { pt n={{0},{0},{0}}; for(int i=0;i<4;i++) n.x[i]=n.y[i]=ONE[i]; *o=n; } return; }
 asqr(hh,h); amul(hhh,h,hh); amul(v,u1,hh); asqr(x,r); fsub(x,x,hhh); fadd(t,v,v); fsub(x,x,t); fsub(t,v,x); amul(y,r,t); amul(t,s1,hhh); fsub(y,y,t); amul(t,h,a->z); amul(z,t,b->z);
 u64 na=fzmask(a->z),nb=fzmask(b->z); fsel(x,x,b->x,na); fsel(y,y,b->y,na); fsel(z,z,b->z,na); fsel(o->x,x,a->x,nb); fsel(o->y,y,a->y,nb); fsel(o->z,z,a->z,nb); }
// k*G, k in [1,2^255), from 1..8 times 2^(8j)*G, j in 0..31: every row is read whole
PF __attribute__((noinline)) static void k_base(pt*o,const u8*table,const u64*k){ pt p={{0},{0},{0}}; for(int i=0;i<4;i++) p.y[i]=ONE[i]; signed char e[64]; int c=0;
 for(int i=0;i<64;i++){ int v=(int)(k[i/16]>>(i%16*4)&15)+c; c=(v+8)>>4; if(i==63) c=0; e[i]=(signed char)(v-(c<<4)); }
 for(int odd=1;odd>=0;odd--){ if(!odd) for(int i=0;i<4;i++) pdbl(&p,&p);
  for(int j=0;j<32;j++){ int d=e[2*j+odd]; int neg=d>>31; int size=(d^neg)-neg; __m256i x=_mm256_setzero_si256(),y=x,s=_mm256_set1_epi32(size); const __m256i*t=(const __m256i*)(table+j*512);
   for(int i=0;i<8;i++){ __m256i m=_mm256_cmpeq_epi32(s,_mm256_set1_epi32(i+1)); x=_mm256_or_si256(x,_mm256_and_si256(m,_mm256_loadu_si256(t+2*i))); y=_mm256_or_si256(y,_mm256_and_si256(m,_mm256_loadu_si256(t+2*i+1))); }
   af q; fe z={0},n; _mm256_storeu_si256((__m256i*)q.x,x); _mm256_storeu_si256((__m256i*)q.y,y); fsub(n,z,q.y); fsel(q.y,q.y,n,(u64)(int64_t)neg);
   u64 w=(u64)size; pmad(&p,&p,&q,0-((w|(0-w))>>63)); } }
 *o=p; }
static int naf(signed char*d,const u64*s,int w){ u64 k[5]={s[0],s[1],s[2],s[3],0}; int top=-1; for(int i=0;i<257;i++){ int v=0; if(k[0]&1){ v=(int)(k[0]&((1u<<w)-1)); if(v>>(w-1)) v-=1<<w; top=i; unsigned __int128 t=(unsigned __int128)k[0]-(__int128)v; 
   if(v>0) k[0]-=(u64)v; else { u64 c=(u64)-v; for(int j=0;j<5&&c;j++){ k[j]+=c; c=k[j]<c; } } } d[i]=(signed char)v; for(int j=0;j<4;j++) k[j]=k[j]>>1|k[j+1]<<63; k[4]>>=1; } return top; }
// u1*G + u2*Q for public scalars; odd: 1,3..63 times G
PF __attribute__((noinline)) static void k_dual(pt*o,const u8*odd,const u64*u1,const u64*u2,const u64*q){ signed char a[257],b[257]; int ta=naf(a,u1,7),tb=naf(b,u2,5); pt t[8],two; for(int i=0;i<4;i++){t[0].x[i]=q[i];t[0].y[i]=q[4+i];t[0].z[i]=ONE[i];}
 pdbl(&two,&t[0]); for(int i=1;i<8;i++) padd(&t[i],&two,&t[i-1],1);
 pt p={{0},{0},{0}}; for(int i=0;i<4;i++) p.x[i]=p.y[i]=ONE[i]; fe zero={0};
 for(int i=ta>tb?ta:tb;i>=0;i--){ pdbl(&p,&p);
  if(b[i]){ pt r=t[(b[i]<0?-b[i]:b[i])/2]; if(b[i]<0) fsub(r.y,zero,r.y); padd(&p,&p,&r,1); }
  if(a[i]){ pt r; const u64*g=(const u64*)(odd+(a[i]<0?-a[i]:a[i])/2*64); words(r.x,g,4); words(r.y,g+4,4); if(a[i]<0) fsub(r.y,zero,r.y);
   // the equal case is rare: test it with the products pmad starts with
   fe zz,u,s,v; asqr(zz,p.z); amul(u,r.x,zz); fsub(u,u,p.x); if(fzero(u)&&!fzero(p.z)){ for(int j=0;j<4;j++) r.z[j]=ONE[j]; padd(&p,&p,&r,1); } else { af m; words(&m,&r,8); pmad(&p,&p,&m,~0ull); } } }
 *o=p; }
// k*Q for a secret k in [1,n): 4-bit windows, all sixteen multiples read each time
PF __attribute__((noinline)) static void k_scalar(pt*o,const u64*k,const u64*q){ pt t[16]; for(int i=0;i<4;i++){t[0].x[i]=0;t[0].y[i]=ONE[i];t[0].z[i]=0;t[1].x[i]=q[i];t[1].y[i]=q[4+i];t[1].z[i]=ONE[i];}
 pdbl(&t[2],&t[1]); for(int i=3;i<16;i++) padd(&t[i],&t[i-1],&t[1],0); pt p=t[0];
 for(int i=63;i>=0;i--){ for(int j=0;j<4;j++) pdbl(&p,&p); __m256i s=_mm256_set1_epi32((int)(k[i/16]>>(i%16*4)&15)),x=_mm256_setzero_si256(),y=x,z=x;
  for(int j=0;j<16;j++){ __m256i m=_mm256_cmpeq_epi32(s,_mm256_set1_epi32(j)); x=_mm256_or_si256(x,_mm256_and_si256(m,_mm256_loadu_si256((__m256i*)t[j].x))); y=_mm256_or_si256(y,_mm256_and_si256(m,_mm256_loadu_si256((__m256i*)t[j].y))); z=_mm256_or_si256(z,_mm256_and_si256(m,_mm256_loadu_si256((__m256i*)t[j].z))); }
  pt r; _mm256_storeu_si256((__m256i*)r.x,x); _mm256_storeu_si256((__m256i*)r.y,y); _mm256_storeu_si256((__m256i*)r.z,z); padd(&p,&p,&r,0); } *o=p; }
static void sqn(u64*o,const u64*a,int n){ asqr(o,a); while(--n) asqr(o,o); }
// a^(p-2)
__attribute__((noinline)) static void k_finv(u64*o,const u64*a){ fe x2,x4,x8,x16,x32,t; asqr(t,a); amul(x2,t,a); sqn(t,x2,2); amul(x4,t,x2); sqn(t,x4,4); amul(x8,t,x4); sqn(t,x8,8); amul(x16,t,x8); sqn(t,x16,16); amul(x32,t,x16);
 sqn(t,x32,32); amul(t,t,a); sqn(t,t,128); amul(t,t,x32); sqn(t,t,32); amul(t,t,x32); sqn(t,t,16); amul(t,t,x16); sqn(t,t,8); amul(t,t,x8); sqn(t,t,4); amul(t,t,x4); sqn(t,t,2); amul(t,t,x2); sqn(t,t,2); amul(o,t,a); }
static void nqn(u64*o,const u64*a,int n){ anml(o,a,a); while(--n) anml(o,o,o); }
// a^(n-2) mod n: the exponent is fixed, and so is the work
__attribute__((noinline)) static void k_oinv(u64*o,const u64*a){ fe w[16],t,x8,x16,x32; for(int i=0;i<4;i++) w[1][i]=a[i]; for(int i=2;i<16;i++) anml(w[i],w[i-1],a);
 nqn(t,w[15],4); anml(x8,t,w[15]); nqn(t,x8,8); anml(x16,t,x8); nqn(t,x16,16); anml(x32,t,x16); nqn(t,x32,64); anml(t,t,x32); nqn(t,t,32); anml(t,t,x32);
 static const u64 e[2]={0xf3b9cac2fc63254full,0xbce6faada7179e84ull}; for(int i=31;i>=0;i--){ nqn(t,t,4); int d=(int)(e[i/16]>>(i%16*4)&15); if(d) anml(t,t,w[d]); } for(int i=0;i<4;i++) o[i]=t[i]; }
// op 0 base (table 16384, k) 1 dual (odd 2048, u1 u2 Q) 2 scalar (k Q) 3 field inverse 4 order inverse; twelve words out
PF static void k_p256(int64_t op,const u8*table,int64_t tn,const u8*in,int64_t n,u64*out){ u64 w[16]; for(int i=0;i<12;i++) out[i]=0; if(n<32||n>128||n%8) return; for(int i=0;i<16;i++) w[i]=0; words(w,in,n/8);
 if(op==0&&tn==16384&&n==32) k_base((pt*)out,table,w); else if(op==1&&tn==2048&&n==128) k_dual((pt*)out,table,w,w+4,w+8); else if(op==2&&n==96) k_scalar((pt*)out,w,w+4); else if(op==3&&n==32) k_finv(out,w); else if(op==4&&n==32) k_oinv(out,w); }
#include <cpuid.h>
static volatile uint8_t neo_native_state;
static __attribute__((noinline,cold)) int64_t neo_native_probe(void){
 unsigned a,b,c,d,m,ok=1; __cpuid(0,m,b,c,d); __cpuid(1,a,b,c,d); int ssse=(c>>9)&1,sse41=(c>>19)&1,clmul=(c>>1)&1,osx=(c>>27)&1;
 unsigned b7=0; if(m>=7){ __cpuid_count(7,0,a,b7,c,d); }
 unsigned lo=0,hi=0; if(osx) __asm__ volatile("xgetbv":"=a"(lo),"=d"(hi):"c"(0));
 if(ssse&&sse41&&((b7>>29)&1)) ok|=2; if(sse41&&clmul) ok|=4; if((lo&6)==6&&((b7>>5)&1)) ok|=8;
 if((lo&6)==6&&((b7>>5)&1)&&((b7>>3)&1)&&((b7>>8)&1)&&((b7>>19)&1)) ok|=16;
 neo_native_state=ok; return ok; }
static inline int64_t level(void){ int64_t s=neo_native_state; return s?s:neo_native_probe(); }
int64_t neo_native_sha256(int64_t s,int64_t d,int64_t n){ if(!(level()&2)) return 0; k_sha256((int64_t*)s,(const uint8_t*)d,n); return 1; }
int64_t neo_native_sha1(int64_t s,int64_t d,int64_t n){ if(!(level()&2)) return 0; k_sha1((int64_t*)s,(const uint8_t*)d,n); return 1; }
int64_t neo_native_crc32(int64_t c,int64_t d,int64_t n){ if(!(level()&4)) return -1; return k_crc32(c,(const uint8_t*)d,n); }
int64_t neo_native_base64_encode(int64_t s,int64_t n,int64_t o,int64_t u){ if(!(level()&8)) return 0; return k_base64_encode((const uint8_t*)s,n,(uint8_t*)o,u); }
int64_t neo_native_base64_decode(int64_t s,int64_t n,int64_t o,int64_t r,int64_t u){ if(!(level()&8)) return 0; return k_base64_decode((const uint8_t*)s,n,(uint8_t*)o,r,u); }
int64_t neo_native_level(void){ return level(); }
int64_t neo_native_sha512(int64_t s,int64_t d,int64_t n){ if(!(level()&16)) return 0; k_sha512((int64_t*)s,(const uint8_t*)d,n); return 1; }
int64_t neo_native_md5(int64_t s,int64_t d,int64_t n){ k_md5((int64_t*)s,(const uint8_t*)d,n); return 1; }
int64_t neo_native_p256(int64_t op,int64_t t,int64_t tn,int64_t w,int64_t n,int64_t o){ if(!(level()&16)) return 0; k_p256(op,(const uint8_t*)t,tn,(const uint8_t*)w,n,(uint64_t*)o); return 1; }
