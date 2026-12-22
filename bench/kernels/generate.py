# Turns clang's LLVM IR for kernels.c into compiler/src/native_kernels.neo:
#   clang -O2 -target x86_64-linux-gnu -fno-builtin -fno-unroll-loops -fno-stack-protector \
#     -fno-asynchronous-unwind-tables -fno-strict-aliasing -fno-vectorize -fno-slp-vectorize \
#     -S -emit-llvm kernels.c -o kernels.ll
#   python3 generate.py kernels.ll ../../compiler/src/native_kernels.neo
# The module in the tree is from clang 19. Test with tests/fixtures/native_kernels.neo
# and tests/fixtures/p256_scalars.neo, which compare the kernels with other
# implementations' results.
import re, sys
t=open(sys.argv[1]).read()
# The .inline forms, which nothing else in a module declares.
t=t.replace('@llvm.memcpy.p0.p0.i64','@llvm.memcpy.inline.p0.p0.i64').replace('@llvm.memset.p0.i64','@llvm.memset.inline.p0.i64')
attrs=dict(re.findall(r'^attributes (#\d+) = \{(.*)\}$',t,re.M))
def feats(a):
    m=re.search(r'"target-features"="([^"]*)"',attrs.get(a,'')); keep=[x for x in m.group(1).split(',') if x in('+sha','+sse4.1','+ssse3','+pclmul','+avx2','+bmi','+bmi2','+adx')] if m else []
    return ',' .join(keep)
def clean(b):
    b=b.replace('%struct.pt','{ [4 x i64], [4 x i64], [4 x i64] }').replace('%struct.af','{ [4 x i64], [4 x i64] }')
    b=re.sub(r', !(tbaa|llvm\.loop|srcloc|range|noundef|prof|unpredictable) ![0-9]+','',b)
    b=re.sub(r' !srcloc ![0-9]+','',b)
    b=re.sub(r'\b(noundef|nocapture|writeonly|readonly|dso_local|local_unnamed_addr|unnamed_addr|nonnull)\b ?','',b)
    b=re.sub(r'range\(i\d+ -?\d+, -?\d+\) ','',b)
    b=re.sub(r'\b(nuw|nsw|disjoint|exact|nneg|samesign) ','',b); b=re.sub(r'\b(nuw|nsw|disjoint|exact|nneg|samesign) ','',b)
    b=re.sub(r'(getelementptr) inbounds ',r'\1 ',b)
    b=re.sub(r' #\d+$','',b,flags=re.M)
    b=re.sub(r'\s+; preds = .*$','',b,flags=re.M)
    b=re.sub(r'%(\d+)\b',lambda m:'%v'+m.group(1),b); b=re.sub(r'^(\d+):',r'v\1:',b,flags=re.M)
    return b
fn={}
for m in re.finditer(r'^define (.*?)@(\w+)\((.*?)\)(.*?)(#\d+) \{\n(.*?)^\}\n',t,re.M|re.S):
    pre,name,params,_,a,body=m.groups()
    ret=re.search(r'(void|i64)\s*$',clean(pre)).group(1)
    ps=[clean(x).strip() for x in params.split(',')] if params.strip() else []
    n=len(ps)
    # clang leaves the entry block unnamed: it is number n
    f=feats(a); flags='alwaysinline' if name=='neo_native_level' else 'noinline'
    if name=='neo_native_probe': flags='cold noinline'
    head='define internal %s @%s(%s) nounwind %s%s {\n'%(ret,name,', '.join(ps),flags,' "target-features"="%s"'%f if f else '')
    if '256' in attrs[a] and f: head=head.replace(' {\n',' "min-legal-vector-width"="256" {\n')
    fn[name]=head+'v%d:\n'%n+clean(body)+'}\n'
decl={m.group(2):clean(m.group(0)).strip() for m in re.finditer(r'^declare (.*?)@([\w.]+)\(.*$',t,re.M)}
globs={m.group(1):re.sub(r'\b(unnamed_addr|local_unnamed_addr|dso_local) ','',m.group(0)).replace('private ','internal ') for m in re.finditer(r'^@([\w.]+) = .*constant.*$',t,re.M)}
def reach(names):
    seen=[]; todo=list(names)
    while todo:
        n=todo.pop(0)
        if n in seen: continue
        seen.append(n); todo+=[x for x in re.findall(r'@(\w+)\(',fn[n].split('{\n',1)[1]) if x in fn and x not in('neo_native_probe','neo_native_level')]
    return seen
def section(names):
    names=reach(names); gl=''.join(globs[g]+'\n' for g in sorted(globs) if re.search('@'+re.escape(g)+r'\b',''.join(fn[n] for n in names)))
    return gl+section_(names)
def section_(names):
    out=''.join(fn[n] for n in names); return re.sub(r'^.*@llvm\.lifetime.*\n','',out,flags=re.M)
S={'nk_probe':'@neo_native_state = internal global i8 0\n'+section(['neo_native_probe','neo_native_level']),
 'nk_sha256':section(['k_sha256','neo_native_sha256']),'nk_sha1':section(['k_sha1','neo_native_sha1']),
 'nk_sha512':section(['neo_native_sha512']),'nk_md5':section(['neo_native_md5']),'nk_p256':section(['neo_native_p256']),
 'nk_crc32':section(['k_crc32','neo_native_crc32']),
 'nk_base64':section(['k_base64_encode','k_base64_decode','neo_native_base64_encode','neo_native_base64_decode'])}
for k in S: S[k]=re.sub(r'@(k_)?((?!neo_|llvm)[A-Za-z][\w.]*)',r'@neo_kernel_\2',S[k])
used=[re.sub(r' (writeonly|nocapture|noalias|readonly)','',decl[k]) for k in sorted(decl) if 'lifetime' not in k and any('@'+k+'(' in v for v in S.values())]
esc=lambda s:s.replace('\\','\\\\').replace('"','\\"')
out='''; Kernels for the hash, carry-less multiply, AVX2 and ADX instructions of x86-64, as
; LLVM IR. They are the bodies of the native_ functions of stdlib/native.neo on
; that target (cg_native in llvm.neo); each asks the processor first and does
; nothing when it lacks the instructions. bench/kernels/generate.py writes this
; file from clang's output for bench/kernels/kernels.c: change them, not it.
import "std:strings"

'''
for k,v in S.items(): out+='fn %s() -> Arr u8 _\n  = "%s"\n'%(k,esc(v))
out+='fn nk_declarations() -> Arr u8 _\n  = "%s"\n'%esc('\n'.join(used)+'\n')
out+='''
; The intrinsics kernels use that neither text nor other declares already: a
; second declaration of one is an error.
private fn nk_declared(borrow text:Arr u8 _, borrow other:Arr u8 _, borrow kernels:Arr u8 _) -> Arr u8 _
  = let lines=nk_declarations() in
    loop (i=0, out="") while i<len(lines)
      next (nk_after(lines,i,10),let name=nk_after(lines,i,64) in let open=nk_after(lines,i,40) in
        if str_find(kernels,str_slice(lines,name-1,open)).present && !str_find(text,str_slice(lines,i,open)).present && !str_find(other,str_slice(lines,i,open)).present then
          concat(out,str_slice(lines,i,nk_after(lines,i,10))) else out) yield out
private fn nk_after(borrow text:Arr u8 n, from:i64, byte:i64) -> i64
  = loop (i=from) while i<n && byte_read_le(text,i,1)!=byte next (i+1) yield if i<n then i+1 else n
; The kernels text calls, for a target that has them. other is in the module too.
fn nk_module(borrow target:Arr u8 _, borrow text:Arr u8 _, borrow other:Arr u8 _) -> Arr u8 _
  = if !str_starts(target,"x86_64-") || !str_find(text,"@neo_native_").present then "" else
    let kernels=concat(nk_probe(),PIECES) in concat(nk_declared(text,other,kernels),kernels)
'''.replace('PIECES',',\n      '.join('if str_find(text,"@neo_native_%s").present then nk_%s() else ""'%(k if k=='base64_' else k+'(',k.strip('_')) for k in ['sha256','sha1','sha512','md5','p256','base64_','crc32']))
open(sys.argv[2],'w').write(out)
