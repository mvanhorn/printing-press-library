package ops
import("context";"encoding/json";"os";"path/filepath";"testing";"time";"vistasocial-pp-cli/internal/snapshots";"vistasocial-pp-cli/internal/vista";"vistasocial-pp-cli/internal/store")
func TestReviewR1OfficialCollectionShapes(t *testing.T){
 b,e:=os.ReadFile("../vista/openapi.json");if e!=nil{t.Fatal(e)};var spec map[string]any;if e=json.Unmarshal(b,&spec);e!=nil{t.Fatal(e)}
 for _,name:=range []string{"automationsSearch","ideasSearch","projectsList","tasksSearch","sharedCalendarsList","tagsSearch"}{
 op,_:=vista.Lookup(name);p:=spec["paths"].(map[string]any)[op.Path].(map[string]any)["post"].(map[string]any);ex:=p["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["example"];raw,_:=json.Marshal(ex)
 snap,e:=snapshots.Capture(context.Background(),name,map[string]any{},op.Schema,1,func(context.Context,map[string]any)(json.RawMessage,error){return raw,nil});if e!=nil{t.Fatal(e)}
 ids:=0;for _,r:=range snap.Rows{if snapshots.StableID(r)!=""{ids++}}
 t.Logf("official %s observed=%d stable_ids=%d complete=%v single_object=%v",name,len(snap.Rows),ids,snap.Complete,snap.Meta["single_object"])
 }
}
func TestReviewR1ScopeCompleteness(t *testing.T){
 now:=time.Date(2026,11,2,12,0,0,0,time.UTC)
 p:=&snapshots.Snapshot{Operation:"postsSearch",Complete:true,Scope:map[string]any{"profile_ids":[]string{"1"},"status":[]string{"SCHEDULED"},"dateFrom":"2026-10-01","dateTo":"2026-10-02","timezone":"America/Monterrey"},Meta:map[string]any{},Rows:[]map[string]any{}}
 profiles:=&snapshots.Snapshot{Operation:"profilesSearch",Complete:true,Meta:map[string]any{},Rows:[]map[string]any{{"id":"1","status":"ok"}}}
 w:=WindowOptions{ProfileIDs:[]string{"1"},From:"2026-11-02",To:"2026-11-08",Timezone:"America/Monterrey"}
 c,e:=Collisions(p,w);if e!=nil{t.Fatal(e)};r,e:=Readiness(p,profiles,w,now);if e!=nil{t.Fatal(e)}
 i:=&snapshots.Snapshot{Operation:"inboxSearch",Complete:true,Scope:map[string]any{"profile_id":[]string{"1"},"has_replies":false,"received_after":"2026-11-01T00:00:00Z"},Meta:map[string]any{},Rows:[]map[string]any{}}
 waiting,e:=Waiting(i,nil,WaitingOptions{WindowOptions:WindowOptions{},Now:now,OlderThan:7*24*time.Hour});if e!=nil{t.Fatal(e)}
 t.Logf("October-only posts, November request: collisions complete=%v rows=%d; readiness complete=%v rows=%d",c.Meta["complete"],len(c.Results),r.Meta["complete"],len(r.Results))
 t.Logf("Inbox since Nov1, older-than7d on Nov2: waiting complete=%v rows=%d",waiting.Meta["complete"],len(waiting.Results))
}
func TestReviewR1PartialMirrorCheckpoint(t *testing.T){
 path:=filepath.Join(t.TempDir(),"test.db");s,e:=snapshots.Open(path);if e!=nil{t.Fatal(e)};defer s.Close();snap:=snapshots.Snapshot{ID:1,Operation:"profilesSearch",Complete:false,FetchedAt:time.Now(),Rows:[]map[string]any{{"id":"1","name":"synthetic"}}};_,_,e=s.Mirror(context.Background(),"profiles",snap);if e!=nil{t.Fatal(e)}
 db,e:=store.OpenReadOnly(path);if e!=nil{t.Fatal(e)};defer db.Close();var complete int;if e=db.DB().QueryRow("SELECT last_attempt_complete FROM sync_state WHERE resource_type=\"profiles\"").Scan(&complete);e!=nil{t.Fatal(e)};t.Logf("snapshot complete=%v; persisted last_attempt_complete=%d",snap.Complete,complete)

}

func TestReviewR1UnsupportedPageControl(t *testing.T){
 op,_:=vista.Lookup("automationsSearch");calls:=0;s,e:=snapshots.Capture(context.Background(),op.OperationID,map[string]any{"page":1},op.Schema,5,func(context.Context,map[string]any)(json.RawMessage,error){calls++;return json.RawMessage(`{"ok":true,"data":{"automations":[{"id":"synthetic"}],"page":1,"hasNextPage":true}}`),nil});if e!=nil{t.Fatal(e)};t.Logf("automationsSearch hasNextPage=true maxPages=5 -> calls=%d complete=%v",calls,s.Complete)
}
