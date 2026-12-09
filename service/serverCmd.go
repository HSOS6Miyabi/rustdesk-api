package service

import (
	"fmt"
	"net"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

type ServerCmdService struct{}

// List
func (is *ServerCmdService) List(page, pageSize uint) (res *model.ServerCmdList) {
	res = &model.ServerCmdList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.ServerCmd{})
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.ServerCmds)
	return
}

// Info
func (is *ServerCmdService) Info(id uint) *model.ServerCmd {
	u := &model.ServerCmd{}
	DB.Where("id = ?", id).First(u)
	return u
}

// Delete
func (is *ServerCmdService) Delete(u *model.ServerCmd) error {
	return DB.Delete(u).Error
}

// Create
func (is *ServerCmdService) Create(u *model.ServerCmd) error {
	res := DB.Create(u).Error
	return res
}

func (is *ServerCmdService) SendCmd(port int, cmd string, arg string) (string, error) {
	return sendServerCommand(net.DialTimeout, port, cmd+" "+arg)
}

func (is *ServerCmdService) SendSocketCmd(ty string, port int, cmd string) (string, error) {
	addr, network := "127.0.0.1", "tcp4"
	if ty == "v6" {
		addr, network = "::1", "tcp6"
	}
	conn, err := net.DialTimeout(network, net.JoinHostPort(addr, fmt.Sprint(port)), 3*time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return exchangeServerCommand(conn, cmd, 2*time.Second, 200*time.Millisecond, 5*time.Second)
}

func (is *ServerCmdService) Update(f *model.ServerCmd) error {
	return DB.Model(f).Updates(f).Error
}
