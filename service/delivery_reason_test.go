package service

import (
 "context"
 "crypto/x509"
 "errors"
 "net"
 "net/textproto"
 "net/url"
 "strings"
 "testing"
)

func TestTypedDeliveryReasonsAndRedaction(t *testing.T) {
 const secret="fixture-never-in-diagnostics"
 tests:=[]struct{name string; input error; smtp,tlsPhase bool; want int16}{
  {name:"dns",input:&url.Error{Op:"Post",URL:"https://host/"+secret,Err:&net.DNSError{Err:"not found",Name:secret}},want:deliveryDNS},
  {name:"timeout before dns",input:&net.DNSError{Err:secret,IsTimeout:true},want:deliveryTimeout},
  {name:"deadline",input:context.DeadlineExceeded,want:deliveryTimeout},
  {name:"connect",input:&net.OpError{Op:"dial",Err:errors.New(secret)},want:deliveryConnect},
  {name:"tls cert",input:x509.HostnameError{Host:secret},want:deliveryTLS},
  {name:"smtp reject",input:&textproto.Error{Code:550,Msg:secret},smtp:true,want:deliverySMTP},
  {name:"smtp tls explicit stage",input:errors.New(secret),smtp:true,tlsPhase:true,want:deliveryTLS},
  {name:"unknown",input:errors.New(secret)},
  {name:"untyped DNS English is not parsed",input:errors.New("lookup failed "+secret)},
  {name:"canceled",input:context.Canceled,want:deliveryCanceled},
 }
 for _,tt:=range tests {t.Run(tt.name,func(t *testing.T){
  var out error
  if tt.smtp {out=classifySMTPDelivery(tt.input,tt.tlsPhase)}else{out=classifyDeliveryTransport(tt.input)}
  got:=deliveryReason(out)
  if (got==nil)!=(tt.want==0)||(got!=nil&&*got!=tt.want){t.Fatal("incorrect stable code")}
  if strings.Contains(safeDeliveryError(out),secret){t.Fatal("diagnostic leaked fixture secret")}
 })}
}
