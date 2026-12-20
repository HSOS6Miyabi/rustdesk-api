package service

import (
 "context"
 "crypto/tls"
 "crypto/x509"
 "errors"
 "fmt"
 "net"
 "net/textproto"
)

// Durable codes. Zero is never written: NULL is historical, unknown, or clear.
// The SQL reporter's labels are verified against this contract.
const (
 deliveryDNS int16 = 1
 deliveryTimeout int16 = 2
 deliveryTLS int16 = 3
 deliveryConnect int16 = 4
 deliveryHTTP int16 = 5
 deliveryProvider int16 = 6
 deliverySMTP int16 = 7
 deliveryConfig int16 = 8
 deliveryCanceled int16 = 9
)

type deliveryError struct { code int16; detail string }
func (e *deliveryError) Error() string { return e.detail }

func reason(code int16, detail string) error { return &deliveryError{code:code,detail:detail} }

func deliveryReason(err error) *int16 {
 if err == nil { return nil }
 var e *deliveryError
 if !errors.As(err,&e) || e.code == 0 { return nil }
 code:=e.code
 return &code
}

// Never copy err.Error() from the transport: a URL, SMTP reply, or TLS/network
// error can include credentials, addresses, or user message content.
func safeDeliveryError(err error) string {
 var e *deliveryError
 if errors.As(err,&e) { return e.detail }
 return "投递失败（无已分类的错误详情）"
}

func classifyDeliveryTransport(err error) error {
 if err == nil { return nil }
 var marked *deliveryError
 if errors.As(err,&marked) { return marked }
 if errors.Is(err,context.Canceled){return reason(deliveryCanceled,"请求已取消")}
 var ne net.Error
 if errors.Is(err,context.DeadlineExceeded)||(errors.As(err,&ne)&&ne.Timeout()){return reason(deliveryTimeout,"请求超时")}
 var de *net.DNSError
 if errors.As(err,&de){return reason(deliveryDNS,"DNS 解析失败")}
 var cert *tls.CertificateVerificationError
 var unknown x509.UnknownAuthorityError
 var hostname x509.HostnameError
 var invalid x509.CertificateInvalidError
 var record tls.RecordHeaderError
 if errors.As(err,&cert)||errors.As(err,&unknown)||errors.As(err,&hostname)||errors.As(err,&invalid)||errors.As(err,&record){return reason(deliveryTLS,"TLS 验证或协商失败")}
 var op *net.OpError
 if errors.As(err,&op)&&op.Op=="dial"{return reason(deliveryConnect,"无法连接")}
 return reason(0,"投递失败（无已分类的错误详情）")
}

func classifySMTPDelivery(err error, tlsPhase bool) error {
 if err==nil{return nil}
 var smtpErr *textproto.Error
 if errors.As(err,&smtpErr)&&smtpErr.Code>=400&&smtpErr.Code<=599{
   return reason(deliverySMTP,fmt.Sprintf("SMTP 拒绝（状态 %d）",smtpErr.Code))
 }
 e:=classifyDeliveryTransport(err)
 if tlsPhase && deliveryReason(e)==nil { return reason(deliveryTLS,"TLS 协商失败") }
 return e
}
