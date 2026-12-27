# Turns clang's LLVM IR for kernels_arm.c into compiler/src/native_kernels_arm.neo:
#   clang -O2 -target aarch64-linux-gnu -march=armv8-a+sha2 -fno-builtin -fno-stack-protector \
#     -fno-asynchronous-unwind-tables -fno-strict-aliasing -fno-vectorize -fno-slp-vectorize \
#     -S -emit-llvm kernels_arm.c -o kernels_arm.ll
#   python3 generate_arm.py kernels_arm.ll ../../compiler/src/native_kernels_arm.neo
# The module in the tree is from clang 19. tests/fixtures/native_kernels.neo tests it.
import re, sys
t=open(sys.argv[1]).read()
def clean(b):
    b=re.sub(r', !(tbaa|llvm\.loop|srcloc|range|noundef|prof) ![0-9]+','',b)
    b=re.sub(r'\b(noundef|nocapture|writeonly|readonly|dso_local|local_unnamed_addr|unnamed_addr|nonnull|nuw|nsw|disjoint|exact|nneg|samesign) ','',b)
    b=re.sub(r'(getelementptr) inbounds ',r'\1 ',b); b=re.sub(r' #\d+$','',b,flags=re.M); b=re.sub(r'\s+; preds = .*$','',b,flags=re.M)
    b=re.sub(r'%(\d+)\b',lambda m:'%v'+m.group(1),b); return re.sub(r'^(\d+):',r'v\1:',b,flags=re.M)
fn={}
for m in re.finditer(r'^define (.*?)@(\w+)\((.*?)\)(.*?)(#\d+) \{\n(.*?)^\}\n',t,re.M|re.S):
    params=clean(m.group(3)); fn[m.group(2)]='define internal i64 @%s(%s) nounwind noinline "target-features"="+sha2" {\nv%d:\n%s}\n'%(m.group(2),params,params.count(',')+1,clean(m.group(6)))
globs={m.group(1):re.sub(r'\b(unnamed_addr|local_unnamed_addr|dso_local) ','',m.group(0)).replace('private ','internal ') for m in re.finditer(r'^@([\w.]+) = .*constant.*$',t,re.M)}
def section(name):
    body=fn[name]; used=[g for g in globs if '@'+g in body]
    out=''.join(globs[g]+'\n' for g in used)+body
    for d in re.finditer(r'^declare .*?@([\w.]+)\(.*$',t,re.M):
        if '@'+d.group(1)+'(' in body and 'lifetime' not in d.group(1): out=clean(d.group(0)).strip()+'\n'+out
    out=re.sub(r'^.*@llvm\.lifetime.*\n','',out,flags=re.M)
    return re.sub(r'@((?!neo_|llvm)[A-Za-z][\w.]*)',r'@neo_kernel_\1',out)
esc=lambda s:s.replace('\\','\\\\').replace('"','\\"')
out='''; SHA-1 and SHA-256 with AArch64's instructions, as LLVM IR: the bodies of
; native_sha1 and native_sha256 of stdlib/native.neo on that target (cg_native
; in llvm.neo). bench/kernels/generate_arm.py writes this file from clang's
; output for bench/kernels/kernels_arm.c: change them, not it.
import "std:strings"

'''
for k in ('sha256','sha1'): out+='private fn nr_%s() -> Arr u8 _\n  = "%s"\n'%(k,esc(section('neo_native_'+k)))
out+='''; Bit 2 of native_level: Linux says in HWCAP (bits 5 and 6) whether the processor
; has the instructions; every Mac with this processor does. 128 marks the answer as known.
private fn nr_probe(borrow auxv:Arr u8 _) -> Arr u8 _
  = if len(auxv)==0 then "define internal i64 @neo_native_level() nounwind alwaysinline { ret i64 130 }\\n" else
    concat("@neo_native_state = internal global i8 0
define internal i64 @neo_native_level() nounwind alwaysinline {
entry:
  %known = load atomic i8, ptr @neo_native_state monotonic, align 1
  %ready = icmp ne i8 %known, 0
  br i1 %ready, label %old, label %new
old:
  %wide = zext i8 %known to i64
  ret i64 %wide
new:
  %made = call i64 @neo_native_probe()
  ret i64 %made
}
define internal i64 @neo_native_probe() nounwind cold noinline {
entry:
  br label %probe
probe:
",auxv,"decide:
  %bits = phi i64 [ 0, %probe ], [ 0, %aux ], [ %value, %match ]
  %sha = and i64 %bits, 96
  %has = icmp eq i64 %sha, 96
  %level = select i1 %has, i64 130, i64 128
  %state = trunc i64 %level to i8
  store atomic i8 %state, ptr @neo_native_state monotonic, align 1
  ret i64 %level
}
")
; The kernels text calls. auxv is LLVM IR that finds HWCAP in Linux's auxiliary
; vector (native_crypto.neo), or empty on a Mac.
fn nr_module(borrow auxv:Arr u8 _, borrow text:Arr u8 _) -> Arr u8 _
  = if !str_find(text,"@neo_native_").present then "" else
    concat(nr_probe(auxv),if str_find(text,"@neo_native_sha256(").present then nr_sha256() else "",
      if str_find(text,"@neo_native_sha1(").present then nr_sha1() else "")
'''
open(sys.argv[2],'w').write(out)
