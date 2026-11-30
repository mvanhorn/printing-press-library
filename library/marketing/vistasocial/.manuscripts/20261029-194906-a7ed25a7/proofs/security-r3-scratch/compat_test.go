package cli
import("testing";"reflect";"vistasocial-pp-cli/internal/vista")
func TestReviewTypedStringArrayCompatibility(t *testing.T){
 for _,tc:=range []struct{args []string;field string;want []string}{
 {[]string{"profiles","--fields","id,name"},"fields",[]string{"id","name"}},
 {[]string{"posts","save","--tags","campaign"},"tags",[]string{"campaign"}},
 {[]string{"posts","save","--media-url","https://example.invalid/clip.mp4"},"media_url",[]string{"https://example.invalid/clip.mp4"}},
 }{root:=RootCmd();cmd,_,err:=root.Find(tc.args);if err!=nil{t.Fatal(err)};var flags []string;for i,x:=range tc.args{if len(x)>1&&x[:2]=="--"{flags=tc.args[i:];break}};if err=cmd.ParseFlags(flags);err!=nil{t.Fatal(err)};op,ok:=vista.Lookup(cmd.Annotations["pp:path"]);if !ok{t.Fatal("missing operation")};input,err:=vistaTypedInput(cmd,op.Schema,false);if err!=nil{t.Errorf("BUG: accepted existing list syntax %v rejected: %v",tc.args,err);continue};got,ok:=input[tc.field].([]string);if !ok||!reflect.DeepEqual(got,tc.want){t.Errorf("unexpected parsed list %v",input[tc.field])}}
}
