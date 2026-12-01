package cli
import("context";"encoding/json";"path/filepath";"strings";"testing";"time";"vistasocial-pp-cli/internal/snapshots")
func TestReviewR3ScalarNumericFlagPrecision(t *testing.T){
 t.Setenv("VISTASOCIAL_HOME",t.TempDir());out,stderr,e:=runRootArgs(t,"profiles","--profile-id","9007199254740993","--dry-run","--json","--no-learn");if e!=nil {t.Fatalf("%v stderr=%s",e,stderr)}
 dec:=json.NewDecoder(strings.NewReader(out));dec.UseNumber();var got map[string]any;if e:=dec.Decode(&got);e!=nil {t.Fatal(e)};input:=got["input"].(map[string]any);t.Logf("scalar profile-id requested=9007199254740993 preview=%v",input["profile_id"])
}

func TestReviewR3WhitespaceProfileFilter(t *testing.T){
 cfg:=isolateOps(t);path:=filepath.Join(t.TempDir(),"mirror.db");db,e:=snapshots.Open(path);if e!=nil {t.Fatal(e)}
 _,e=db.Save(context.Background(),snapshots.Snapshot{Operation:"postsSearch",FetchedAt:time.Now(),Complete:true,Scope:map[string]any{"status":[]string{"SCHEDULED"},"profile_ids":[]string{"1","2"}},Rows:[]map[string]any{{"id":"a","profile_id":"2","status":"SCHEDULED","publish_at":"2026-11-03T18:00:00Z"},{"id":"b","profile_id":"2","status":"SCHEDULED","publish_at":"2026-11-03T18:00:00Z"}}});db.Close();if e!=nil {t.Fatal(e)}
 for _,ids:=range []string{"1,2","1, 2"}{r,e:=decodeOpsOutput(t,opsTestCommand("collisions",&rootFlags{asJSON:true,configPath:cfg}),[]string{"--db",path,"--profile-ids",ids});if e!=nil {t.Fatal(e)};t.Logf("accepted profile-ids=%q observed_collisions=%d",ids,len(r.Results))}
}
