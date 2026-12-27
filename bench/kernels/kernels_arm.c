// SHA-1 and SHA-256 for AArch64's instructions; generate_arm.py makes compiler/src/native_kernels_arm.neo of it.
#include <stdint.h>
#include <arm_neon.h>
static const uint32_t K256[64]={
 0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,
 0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,
 0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,
 0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2};
// Eight or five words below 2^32, each in 64 bits, as std:sha256 and std:sha1 keep them.
#define IN(p) vcombine_u32(vmovn_u64(vld1q_u64((const uint64_t*)(p))),vmovn_u64(vld1q_u64((const uint64_t*)(p)+2)))
#define OUT(p,v) (vst1q_u64((uint64_t*)(p),vmovl_u32(vget_low_u32(v))),vst1q_u64((uint64_t*)(p)+2,vmovl_high_u32(v)))
#define W(p) vreinterpretq_u32_u8(vrev32q_u8(vld1q_u8(p)))
int64_t neo_native_sha256(int64_t s,int64_t at,int64_t n){
 int64_t*st=(int64_t*)s; const uint8_t*d=(const uint8_t*)at; uint32x4_t x=IN(st),y=IN(st+4);
 for(;n>0;n--,d+=64){ uint32x4_t x0=x,y0=y,a=W(d),b=W(d+16),c=W(d+32),e=W(d+48);
  for(int i=0;i<64;i+=4){
   uint32x4_t k=vaddq_u32(a,vld1q_u32(K256+i)),t=x; x=vsha256hq_u32(x,y,k); y=vsha256h2q_u32(y,t,k);
   if(i<48){ uint32x4_t w=vsha256su1q_u32(vsha256su0q_u32(a,b),c,e); a=b; b=c; c=e; e=w; } else { a=b; b=c; c=e; } }
  x=vaddq_u32(x,x0); y=vaddq_u32(y,y0); }
 OUT(st,x); OUT(st+4,y); return 1; }
int64_t neo_native_sha1(int64_t s,int64_t at,int64_t n){
 int64_t*st=(int64_t*)s; const uint8_t*d=(const uint8_t*)at; uint32x4_t x=IN(st); uint32_t e=(uint32_t)st[4];
 for(;n>0;n--,d+=64){ uint32x4_t x0=x,a=W(d),b=W(d+16),c=W(d+32),f=W(d+48); uint32_t e0=e;
  for(int i=0;i<20;i++){
   uint32x4_t k=vaddq_u32(a,vdupq_n_u32(i<5?0x5a827999:i<10?0x6ed9eba1:i<15?0x8f1bbcdc:0xca62c1d6)); uint32_t t=vsha1h_u32(vgetq_lane_u32(x,0));
   x=i<5?vsha1cq_u32(x,e,k):i<10||i>=15?vsha1pq_u32(x,e,k):vsha1mq_u32(x,e,k); e=t;
   if(i<16){ uint32x4_t w=vsha1su1q_u32(vsha1su0q_u32(a,b,c),f); a=b; b=c; c=f; f=w; } else { a=b; b=c; c=f; } }
  x=vaddq_u32(x,x0); e+=e0; }
 OUT(st,x); st[4]=e; return 1; }
