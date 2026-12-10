#!/usr/bin/env bash
# Run the solar acceptance fixture in native macOS windows. It never starts an actual proxy.
set -euo pipefail
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$repo"
test "$(uname -s)" = Darwin || { echo "This probe uses macOS Metal."; exit 1; }
mkdir -p .tmp
probe=$(mktemp -d "$PWD/.tmp/solar-probe.XXXXXX")
trap 'rm -rf "$probe"' EXIT
out=${1:-$(mktemp -d /private/tmp/myclash-solar-acceptance.XXXXXX)}
mkdir -p "$out"
out=$(cd "$out" && pwd)
mode=${2:-performance}
cat > "$probe/main.go" <<'SOLAR_NATIVE_GO'
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/myclash/myclash/internal/app"
	appui "github.com/myclash/myclash/internal/ui"
	_ "github.com/myclash/myclash/locales"
)

var variant="current"
var started=time.Now()
var full = os.Getenv("SOLAR_PERF_ONLY")!="1"
var targeted = os.Getenv("SOLAR_TARGETED")=="1"
var noMotionCaptures = os.Getenv("SOLAR_NO_MOTION_CAPTURES")=="1"

func main(){
	runtime.LockOSThread()
	mygo.App.OnWindowAllClosed(func(){})
	root:=os.Getenv("SOLAR_EVIDENCE")
	if root==""{root="/private/tmp/myclash-solar-evidence"}
	if err:=os.MkdirAll(root,0755);err!=nil{log.Fatal(err)}
	f,err:=os.Create(filepath.Join(root,variant+".jsonl"));if err!=nil{log.Fatal(err)};defer f.Close()
	out:=json.NewEncoder(f)
	record:=func(tag string,v map[string]any){v["case"]=tag;if e:=out.Encode(v);e!=nil{log.Fatal(e)}}
	a:=app.NewWithState(app.DefaultSnapshot());a.SolarProbeUpdate("fixture",0);s:=appui.New(a)
	paths:=[]string{"/","/proxies","/profiles","/connections","/rules","/logs","/unlock","/settings"}
	if os.Getenv("SOLAR_PROBE_START")=="proxies"{s.Navigate("/proxies")}
	mygo.App.WhenReady(func(){
		var first atomic.Int64
		var frames atomic.Uint64
		var accel atomic.Bool
		makeWindow:=func()*mygo.Window{return mygo.NewWindow(mygo.WindowOptions{Title:"MyClash Solar Acceptance",Width:900,Height:600,MinWidth:900,MinHeight:600,AlwaysOnTop:true,Content:mygoui.View(func(c *mygoui.Context){
			s.View(c)
			mygoui.Box(c).Fill().Absolute().Draw(func(p *mygoui.Painter,_ mygoui.Rect){
				frames.Add(1)
				if first.Load()==0{accel.Store(p.Accelerated());first.Store(time.Since(started).Nanoseconds())}
			})
		})})}
		w:=makeWindow()
		s.Attach(w);a.Attach(w);w.Focus()
		var device objc.ID
		if lib,e:=purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal",purego.RTLD_LAZY|purego.RTLD_LOCAL);e==nil{
			var create func() objc.ID
			purego.RegisterLibFunc(&create,lib,"MTLCreateSystemDefaultDevice");device=create()
		}
		go func(){
			defer mygo.RunOnMain(mygo.App.Quit)
			run:=func(fn func()){done:=make(chan struct{});mygo.RunOnMain(func(){fn();close(done)});<-done}
			up:=func(act string,n int){run(func(){a.SolarProbeUpdate(act,n);w.Invalidate()})}
			peek:=func()map[string]any{var v map[string]any;run(func(){v=s.SolarProbe()});v["drawCount"]=frames.Load();return v}
			note:=func(tag string){
				v:=peek()
				if b,e:=exec.Command("/bin/ps","-o","rss=","-p",strconv.Itoa(os.Getpid())).Output();e==nil{v["rssKiB"],_=strconv.ParseInt(strings.TrimSpace(string(b)),10,64)}
				if device!=0{v["metalDeviceAllocatedBytes"]=objc.Send[uint64](device,objc.RegisterName("currentAllocatedSize"))}
				record(tag,v)
			}
			nav:=func(path string){run(func(){s.Navigate(path);w.Invalidate()})}
			capture:=func(name string){
				b,e:=w.CapturePage();if e!=nil{log.Fatal(e)}
				if e=os.WriteFile(filepath.Join(root,name+".png"),b,0644);e!=nil{log.Fatal(e)}
				c,e:=png.DecodeConfig(bytes.NewReader(b));if e!=nil{log.Fatal(e)}
				r:=w.ContentBounds();record("capture",map[string]any{"file":name+".png","pixelW":c.Width,"pixelH":c.Height,"dipW":r.Width,"dipH":r.Height})
			}
			time.Sleep(740*time.Millisecond)
			record("startup",map[string]any{"firstDrawMs":float64(first.Load())/1e6,"accelerated":accel.Load(),"path":peek()["path"]})
			note("cold-settled")
			if os.Getenv("SOLAR_PROBE_START")=="proxies"{return}
			if targeted {
				nav("/logs");time.Sleep(770*time.Millisecond)
				nav("/");time.Sleep(180*time.Millisecond);up("confirmed",0);time.Sleep(1120*time.Millisecond);note("return-confirmed")
				nav("/logs");time.Sleep(770*time.Millisecond)
				nav("/");time.Sleep(180*time.Millisecond);up("standby",0);time.Sleep(1120*time.Millisecond);note("return-revoked")
				nav("/logs");time.Sleep(770*time.Millisecond)
				nav("/");time.Sleep(180*time.Millisecond);up("failed",0);time.Sleep(1120*time.Millisecond);note("return-failed")
				run(s.SolarProbeDelay);nav("/proxies");time.Sleep(60*time.Millisecond);nav("/");time.Sleep(60*time.Millisecond);nav("/proxies")
				time.Sleep(860*time.Millisecond);note("same-target")
				nav("/profiles");time.Sleep(60*time.Millisecond);note("before-hide");run(func(){s.ToggleVisible()});time.Sleep(90*time.Millisecond);note("hidden-start")
				nav("/");up("confirmed",0);time.Sleep(550*time.Millisecond);note("hidden-end");run(func(){s.ToggleVisible()})
				time.Sleep(350*time.Millisecond);note("shown-latest")
				nav("/rules");time.Sleep(40*time.Millisecond)
				run(func(){a.SetLightweightHooks(app.LightweightHooks{
					DestroyWindow:func(){s.Attach(nil);a.Attach(nil);w.Destroy();w=nil},
					CreateWindow:func(){w=makeWindow();s.Attach(w);a.Attach(w);w.Focus();w.Invalidate()},
				});a.EnterLightweightMode()})
				time.Sleep(740*time.Millisecond);note("destroyed-lightweight")
				run(s.Show)
				time.Sleep(720*time.Millisecond);note("recreated-latest")
				for round:=0;round<5;round++ {
					up("instant",1);for _,path:=range paths{nav(path);time.Sleep(100*time.Millisecond)};note(fmt.Sprintf("resources-round-%d",round+1))
				}
				fmt.Println("targeted acceptance saved",root);return
			}
			if variant!="baseline" && full{
				up("instant",1)
				for _,size:=range []struct{name string;w,h int}{{"reference",1050,700},{"wide",1600,660},{"minimum",900,600},{"short",1180,600}}{
					run(func(){w.SetContentSize(size.w,size.h)})
					time.Sleep(140*time.Millisecond)
					for i,path:=range paths{nav(path);time.Sleep(220*time.Millisecond);capture(fmt.Sprintf("%s-%02d",size.name,i))}
				}
				run(func(){w.SetContentSize(900,600)});nav("/");time.Sleep(240*time.Millisecond);up("instant",0)
			}
			for _,state:=range []string{"pending","failed","sys-on","confirmed","sys-off","standby"}{
				up(state,0);time.Sleep(940*time.Millisecond);note("switch-"+state)
				if variant!="baseline" && full && state=="confirmed"{capture("home-horizon")}
			}
			up("confirmed",0);time.Sleep(920*time.Millisecond)
			for _,r:=range []struct{path,event string}{{"/","traffic"},{"/logs","logs"}}{
				nav(r.path);time.Sleep(940*time.Millisecond);note("refresh-"+r.event+"-start")
				for i:=0;i<30;i++{up(r.event,i);time.Sleep(100*time.Millisecond)}
				note("refresh-"+r.event+"-end")
			}
			if variant!="baseline" && full{
				fly:=func(id,from,to int,horizon,prototype bool){
					up("instant",1);nav(paths[from]);time.Sleep(110*time.Millisecond)
					up("instant",0);time.Sleep(26*time.Millisecond)
					before:=peek();nav(paths[to]);at:=time.Now();moving:=false
					if prototype && !noMotionCaptures{time.Sleep(216*time.Millisecond);capture(fmt.Sprintf("route-%02d-%d-%d-mid",id,from,to))}
					for time.Since(at)<1050*time.Millisecond{
						v:=peek();moving=moving||v["flight"]==true||v["frames"]!=before["frames"]
						if time.Since(at)>50*time.Millisecond && moving&&v["flight"]==false{break};time.Sleep(14*time.Millisecond)
					}
					v:=peek(); moving=moving||v["frames"]!=before["frames"];v["route"]=id;v["source"]=paths[from];v["target"]=paths[to];v["horizon"]=horizon
					v["elapsedMs"]=time.Since(at).Milliseconds();v["didMove"]=moving;record("flight",v)
				}
				up("standby",0);id:=0
				for i:=range paths{for j:=i+1;j<len(paths);j++{id++;p:=id==1||id==7||id==12;fly(id,i,j,false,p);fly(id,j,i,false,p)}}
				up("confirmed",0);for j:=1;j<len(paths);j++{fly(j,0,j,true,false);fly(j,j,0,true,false)}
				nav("/rules");time.Sleep(70*time.Millisecond);run(w.Hide);time.Sleep(105*time.Millisecond);note("hidden-start")
				nav("/");up("standby",0);time.Sleep(620*time.Millisecond);note("hidden-end");run(w.Show);time.Sleep(300*time.Millisecond);note("shown")
				run(s.SolarProbeDelay);nav("/proxies");time.Sleep(58*time.Millisecond);nav("/");time.Sleep(58*time.Millisecond);nav("/proxies");time.Sleep(940*time.Millisecond);note("redirect-latest")
				for round:=0;round<3;round++{
					up("instant",1);for _,path:=range paths{nav(path);time.Sleep(102*time.Millisecond)};note(fmt.Sprintf("resources-round-%d",round+1))
				}
			}
			if os.Getenv("SOLAR_SKIP_FINAL_IDLE")!="1" {up("instant",1);nav("/");time.Sleep(60*time.Second);note("idle-60s")}
			fmt.Println("acceptance data saved:",filepath.Join(root,variant+".jsonl"))
		}()
	})
	if err:=mygo.App.Run();err!=nil{log.Fatal(err)}
}
SOLAR_NATIVE_GO
cat > "$probe/app-probe.go.overlay" <<'SOLAR_APP_OVERLAY'
package app

import "fmt"

// SolarProbeUpdate publishes synthetic acceptance data without touching the network.
func (a *App) SolarProbeUpdate(action string, tick int) {
	a.publish(func(s *Snapshot) {
		switch action {
		case "fixture":
			s.Home.Profile = ProfileView{HasProfile:true,Usable:true,Name:"本地验收"}
			s.NetDiag.HasLocalGeo=true; s.NetDiag.LocalLat=31.23; s.NetDiag.LocalLon=121.47
			s.Run.Phase=PhaseReady
			group:=GroupView{Name:"验收策略组",Type:"Selector",Now:"东京",Selectable:true,
				Nodes:[]NodeView{{Name:"东京",Available:true,Delay:43},{Name:"巴黎",Available:true,Delay:82}}}
			a.allGroups=[]GroupView{group}; a.rebuildProxies(s)
		case "standby":
			s.Sysproxy.Enabled=false; s.System.Tun.Active=false; s.System.Tun.Enabled=false; s.System.Tun.Starting=false
		case "pending":
			s.System.Tun.Enabled=true; s.System.Tun.Starting=true; s.System.Tun.Active=false
		case "confirmed":
			s.System.Tun.Enabled=true; s.System.Tun.Starting=false; s.System.Tun.Active=true
		case "failed":
			s.System.Tun.Enabled=false; s.System.Tun.Starting=false; s.System.Tun.Active=false
			s.System.Tun.FailureKind=TunFailureVerify
		case "sys-on":
			s.Sysproxy.Enabled=true
		case "sys-off":
			s.Sysproxy.Enabled=false
		case "traffic":
			s.Traffic.Ready=true; s.Traffic.Down=float64(4096*tick); s.Traffic.Up=float64(1024*tick)
			s.Traffic.DownValue=fmt.Sprint(tick*4); s.Traffic.DownUnit="KB/s"
		case "logs":
			s.Logs.StreamConnected=true
			s.Logs.Entries=[]LogEntryVM{{Seq:uint64(tick+1),Time:"12:00:00",Level:"info",Source:"kernel",Message:fmt.Sprintf("验收日志 %d",tick)}}
		case "instant":
			s.Settings.Config.ReduceMotion=tick!=0
		}
	})
	a.flush()
}
SOLAR_APP_OVERLAY
cat > "$probe/ui-probe.go.overlay" <<'SOLAR_UI_OVERLAY'
package ui

import (
	"time"
	"image"
	"github.com/egoist/mygo"
	"github.com/myclash/myclash/internal/ui/assets"
)

// SolarProbe returns numeric counters for the temporary acceptance harness.
func (s *Shell) SolarProbe() map[string]any {
	p:=map[string]any{"path":s.router.Path(),"connect":s.homeConnectProgress,"flight":!s.solarCamera.flight.start.IsZero(),
		"earthWeight":s.solarCamera.earthWeight,"yaw":s.earth.curYaw}
	if s.solar!=nil {
		m:=s.solar.stats
		p["frames"]=m.frameRequests;p["shades"]=m.earthShades;p["earthCaptures"]=m.earthSurfaceRenders
		p["body"]=m.bodyDraws;p["candidate"]=m.visible;p["skyCaptures"]=m.surfaceRenders
		p["loads"]=m.loads;p["loaded"]=m.loaded;p["uploads"]=m.uploadSubmissions;p["reuse"]=m.reusedSlots
		p["slots"]=m.peakTextureSlots;p["pending"]=m.peakPendingSlots
	}
	return p
}

// SolarProbeDelay controls decode completion for native tests without changing shipping code.
func (s *Shell) SolarProbeDelay() {
	if s.solar!=nil {
		s.solar.load=func(name string, done func(*image.RGBA,error)){
			go func(){
				if name=="mercury" || name=="venus" {time.Sleep(500*time.Millisecond)}
				pixels,err:=assets.DecodeSolarTexture(name)
				mygo.RunOnMain(func(){done(pixels,err)})
			}()
		}
	}
}
SOLAR_UI_OVERLAY
python3 - "$repo" "$probe" <<'SOLAR_OVERLAYS_PY'
from pathlib import Path
import json, subprocess, sys

repo, probe = map(Path, sys.argv[1:])
def overlay(root, source, shader=None):
    entries = {str(root / 'internal/app/solar_probe_overlay.go'): str(source / 'app-probe.go.overlay'),
               str(root / 'internal/ui/solar_probe_overlay.go'): str(source / 'ui-probe.go.overlay')}
    if shader:
        entries[str(root / 'internal/ui/earth_globe.go')] = str(shader)
    (source / 'overlay.json').write_text(json.dumps({'Replace': entries}))
overlay(repo, probe)
base = probe / 'base'
base.mkdir()
archive = subprocess.Popen(['git','-C',str(repo),'archive','ab9c37c'],stdout=subprocess.PIPE)
with archive.stdout:
    subprocess.run(['tar','-x','-C',str(base)],stdin=archive.stdout,check=True)
if archive.wait():
    raise SystemExit('baseline archive failed')
source = base / '.solar-probe'
source.mkdir()
(source/'main.go').write_text((probe/'main.go').read_text())
fixture = (probe/'app-probe.go.overlay').read_text()
(source/'app-probe.go.overlay').write_text(fixture.replace('s.Settings.Config.ReduceMotion=tick!=0',''))
(source/'ui-probe.go.overlay').write_text("""
package ui
var solarBaselineShades,solarBaselineFrames uint64
func (s *Shell) SolarProbe() map[string]any {
  return map[string]any{"path":s.router.Path(),"connect":s.homeConnectProgress,
    "shades":solarBaselineShades,"frames":solarBaselineFrames}
}
func (s *Shell) SolarProbeDelay() {}
""")
g = (base/'internal/ui/earth_globe.go').read_text()
g = g.replace('prog.Draw(pt, r, shader.Options{','solarBaselineShades++\n\tprog.Draw(pt, r, shader.Options{',1)
for rate in ('60','earthAmbientFPS'):
    g = g.replace(f'pt.AnimationFrameRate({rate})',f'solarBaselineFrames++\n\t\t\tpt.AnimationFrameRate({rate})')
shader = source/'earth-globe.go.overlay'
shader.write_text(g)
overlay(base, source, shader)
SOLAR_OVERLAYS_PY
go build -buildvcs=false -overlay "$probe/overlay.json" -o "$probe/current" "$probe/main.go"
case "$mode" in
  performance)
    (cd "$probe/base" && go build -buildvcs=false -overlay .solar-probe/overlay.json \
      -ldflags '-X main.variant=baseline' -o "$probe/baseline" .solar-probe/main.go)
    SOLAR_EVIDENCE="$out/cold-proxies" SOLAR_PROBE_START=proxies SOLAR_PERF_ONLY=1 "$probe/current"
    SOLAR_EVIDENCE="$out/perf" SOLAR_PERF_ONLY=1 "$probe/baseline"
    SOLAR_EVIDENCE="$out/perf" SOLAR_PERF_ONLY=1 "$probe/current"
    ;;
  routes)
    SOLAR_EVIDENCE="$out/routes" SOLAR_NO_MOTION_CAPTURES=1 "$probe/current"
    ;;
  prototypes)
    SOLAR_EVIDENCE="$out/prototypes" "$probe/current"
    ;;
  targeted)
    SOLAR_EVIDENCE="$out/targeted" SOLAR_TARGETED=1 "$probe/current"
    ;;
  *)
    echo "usage: $0 [output directory] [performance|routes|prototypes|targeted]" >&2
    exit 2
    ;;
esac
echo "Evidence: $out"
