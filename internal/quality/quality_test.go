package quality
import "testing"
func TestParseAndDecisions(t *testing.T){r:=Parse("Example.Show.S02E03E04.1080p.WEB-DL.x265");if r.Title!="Example Show"||r.Season!=2||len(r.Episodes)!=2||r.Episodes[1]!=4||r.Quality!="WEB-DL 1080p"{t.Fatalf("%+v",r)}
 p:=Profile{Qualities:[]string{"HDTV 720p","WEB-DL 1080p"},Upgrade:true,Cutoff:"WEB-DL 1080p",MaxMB:5000,Formats:[]Format{{"HEVC","(?i)x265",10}}}
 if d:=Evaluate(p,"Show.S02E03.1080p.WEB-DL.x265",1<<30,"HDTV 720p",0);!d.Accepted||d.Score!=10{t.Fatal(d)}
 for _,x:=range []struct{name,current string;size int64}{{"Show.S02E03.1080p.WEB-DL","WEB-DL 1080p",1<<30},{"Show.S02E03.1080p.WEB-DL","",6<<30},{"Show.S02E03.CAM","",1<<30}}{if d:=Evaluate(p,x.name,x.size,x.current,0);d.Accepted{t.Fatal(d)}}
}
func TestGroupedQuality(t *testing.T){p:=Profile{Groups:[][]string{{"WEBRip 1080p","WEB-DL 1080p"}},Upgrade:true};if Evaluate(p,"Show.1080p.WEB-DL",1,"WEBRip 1080p",0).Accepted{t.Fatal("equal quality must not duplicate")}}
