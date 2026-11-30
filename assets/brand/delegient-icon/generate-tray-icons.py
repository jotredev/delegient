import sys
from PIL import Image, ImageDraw
D=sys.argv[1]; A=sys.argv[2]
S=16  # supersample
def robot(size):
    W=size*S; im=Image.new('L',(W,W),0); d=ImageDraw.Draw(im); u=W/20
    # helmet (shifted right)
    d.ellipse((5*u,5*u,18*u,17*u),fill=255)
    # ear
    d.rounded_rectangle((16.6*u,8.8*u,19*u,13.2*u),radius=1*u,fill=255)
    # visor (hole)
    d.rounded_rectangle((6.6*u,7.9*u,16.2*u,14.1*u),radius=2.6*u,fill=0)
    # eyes
    d.ellipse((8.4*u,9.7*u,10.9*u,12.2*u),fill=255); d.ellipse((11.9*u,9.7*u,14.4*u,12.2*u),fill=255)
    # hand + baton, separate from the helmet
    d.ellipse((0.6*u,9.4*u,3.4*u,12.2*u),fill=255)
    d.line((2*u,10.8*u,5.4*u,0.8*u),fill=255,width=int(1.3*u))
    return im.resize((size,size),Image.LANCZOS)
def template(mask):
    out=Image.new('RGBA',mask.size,(0,0,0,0)); out.putalpha(mask); return out
for scale,suf in ((1,''),(2,'@2x')):
    s=20*scale
    r=robot(s); template(r).save(f'{A}/trayIconTemplate{suf}.png')
    old=Image.open(f'{A}/trayAwakeIconTemplate{suf}.png').convert('RGBA')
    new=Image.new('RGBA',old.size,(0,0,0,0))
    cup=old.crop((s,0,old.width,old.height)); new.paste(cup,(s,0))
    new.alpha_composite(template(r),(0,0)); new.save(f'{A}/trayAwakeIconTemplate{suf}.png')
for n in ('trayIconTemplate@2x.png','trayAwakeIconTemplate@2x.png'):
    im=Image.open(f'{A}/{n}'); bg=Image.new('RGBA',im.size,(255,255,255,255)); bg.alpha_composite(im)
    bg.resize((im.width*8,im.height*8),Image.NEAREST).save(f'{D}/new-{n}')
    dk=Image.new('RGBA',im.size,(40,40,44,255)); w=Image.new('RGBA',im.size,(255,255,255,0)); w.putalpha(im.getchannel('A')); dk.alpha_composite(w)
    dk.resize((im.width*4,im.height*4),Image.LANCZOS).save(f'{D}/dark-{n}')
