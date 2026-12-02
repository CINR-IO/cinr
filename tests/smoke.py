"""Isolated container authentication, persistence, backup and restore acceptance smoke."""
import http.cookiejar, json, os, re, sqlite3, subprocess, tempfile, time, urllib.request, urllib.parse, urllib.error
BASE='http://127.0.0.1:18080'
ADMIN='ci-smoke-password-2026'
def docker(*args):
    return subprocess.check_output(['docker',*args],text=True).strip()
def client():
    return urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
def request(c,path,data=None,action=True):
    headers={}
    if data is not None:
        data=json.dumps(data).encode(); headers['Content-Type']='application/json'
        if action: headers['X-CINR-Action']='smoke'
    return c.open(urllib.request.Request(BASE+path,data=data,headers=headers),timeout=30)
def denied(c,path,status,data=None,action=True):
    try: request(c,path,data,action)
    except urllib.error.HTTPError as e: assert e.code==status,(path,e.code,status)
    else: raise AssertionError('Expected rejection: '+path)
def login(c,user,password):
    time.sleep(1.1)
    c.open(urllib.request.Request(BASE+'/login',data=urllib.parse.urlencode({'username':user,'password':password}).encode()),timeout=30).read()
def wait():
    for _ in range(30):
        try:
            if urllib.request.urlopen(BASE+'/healthz',timeout=2).status==200: return
        except (OSError,urllib.error.URLError): pass
        time.sleep(1)
    raise AssertionError('Server did not become healthy')
try:
    docker('volume','create','cinr-smoke-config')
    docker('run','-d','--name','cinr-smoke','-p','127.0.0.1:18080:8080','-v','cinr-smoke-config:/config','-e','CINR_PASSWORD='+ADMIN,'cinr:test')
    wait(); anonymous=client();denied(anonymous,'/api/media?kind=movie',401)
    admin=client();login(admin,'admin',ADMIN)
    profile={'kind':'movie','name':'Smoke HD','qualities':['WEB-DL 1080p'],'upgrade':True,'cutoff':'WEB-DL 1080p','min_mb':0,'max_mb':20000}
    denied(admin,'/api/profiles',403,profile,False)
    assert request(admin,'/api/profiles',profile).status==204
    assert request(admin,'/api/users',{'name':'viewer','password':'viewer-smoke-password','role':'viewer'}).status==204
    viewer=client();login(viewer,'viewer','viewer-smoke-password');assert request(viewer,'/api/media?kind=movie').status==200
    denied(viewer,'/api/profiles',403,profile);denied(viewer,'/api/download-clients',403)
    docker('restart','cinr-smoke');wait()
    assert json.load(request(admin,'/api/profiles?kind=movie'))[0]['name']=='Smoke HD'
    response=request(admin,'/api/backup',{})
    name=response.headers['Content-Disposition'].split('filename=')[1]
    assert re.fullmatch(r'cinr-[0-9T.]+\.db',name),name
    with tempfile.TemporaryDirectory() as directory:
        path=os.path.join(directory,'snapshot.db');open(path,'wb').write(response.read())
        db=sqlite3.connect(path);assert db.execute('pragma integrity_check').fetchone()[0]=='ok';assert db.execute('select count(*) from quality_profiles').fetchone()[0]==1;db.close()
    # Restore must be refused while the server holds the configuration volume lock.
    running_restore=subprocess.run(['docker','run','--rm','-v','cinr-smoke-config:/config','cinr:test','restore',name],capture_output=True,text=True)
    assert running_restore.returncode!=0 and 'configuration is in use' in running_restore.stderr
    docker('stop','cinr-smoke')
    docker('run','--rm','-v','cinr-smoke-config:/config','cinr:test','restore',name)
    docker('start','cinr-smoke');wait();denied(admin,'/api/profiles?kind=movie',401)
    admin=client();login(admin,'admin',ADMIN)
    assert json.load(request(admin,'/api/profiles?kind=movie'))[0]['name']=='Smoke HD'
    print('Container auth, roles, restart persistence, backup integrity and offline restore passed')
finally:
    subprocess.run(['docker','rm','-f','cinr-smoke'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    subprocess.run(['docker','volume','rm','cinr-smoke-config'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
