package app

import (
 "context"
 "io"
 "net/http"
 "strings"
 "testing"
)

func TestAutoRelayFallback(t *testing.T) {
 for _,tc:=range []struct{ firstOK,secondOK,auto,cancel,wantFallback,wantOK bool }{
  {true,false,true,false,false,true},{false,true,true,false,true,true},{false,false,true,false,true,false},{false,true,false,false,false,false},{false,true,true,true,false,false},
 }{
  ctx,cancel:=context.WithCancel(context.Background())
  fallback:=false
  client:=func(ok bool,body string)*http.Client{return &http.Client{Transport:uguuTestTransport(func(*http.Request)(*http.Response,error){
   status:=503;if ok{status=200};if tc.cancel{cancel()}
   return &http.Response{StatusCode:status,Body:io.NopCloser(strings.NewReader(body))},nil
  })}}
  _,err:=uploadLitterFirst(ctx,client(tc.firstOK,"https://litter.catbox.moe/test.png"),func()*http.Client{fallback=true;return client(tc.secondOK,`{"success":true,"files":[{"url":"https://h.uguu.se/test.png"}]}`)},[]byte("probe"),"image/png",tc.auto)
  cancel();if fallback!=tc.wantFallback || (err==nil)!=tc.wantOK {t.Fatalf("case %+v fallback=%v err=%v",tc,fallback,err)}
 }
}
