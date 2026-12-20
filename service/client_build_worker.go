package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
)

type clientBuildSource struct {
	URL string
	SHA256 string
	Size int64
}

func buildClientHTTP() *http.Client {
	return &http.Client{
		Timeout:4*time.Minute,
		CheckRedirect:func(req *http.Request,via []*http.Request)error{
			if len(via)>=6{return errors.New("too many release download redirects")}
			hostname:=strings.ToLower(req.URL.Hostname())
			if req.URL.Scheme!="https" || (
				hostname!="github.com" &&
                hostname!="api.github.com" &&
				hostname!="release-assets.githubusercontent.com" &&
				hostname!="objects.githubusercontent.com") {
				return errors.New("client download redirected to an untrusted server")
			}
			return nil
		},
	}
}

func writeClientPackage(task *model.ClientBuildTask,source clientBuildSource,client *http.Client)(string,int64,error){
    return writeClientPackageContext(context.Background(),task,source,client)
}
func writeClientPackageContext(parent context.Context,task *model.ClientBuildTask,source clientBuildSource,client *http.Client)(string,int64,error){
	if task==nil||task.Id==0{return "",0,errors.New("invalid client download information")}
	return writeClientPackageInFolder(parent,task,source,client,clientBuildTaskFolder(task.Id))
}

func clientBuildTaskFolder(id uint) string {
	return filepath.Join(clientBuildRoot(),fmt.Sprintf("%d",id))
}

func writeClientPackageInFolder(parent context.Context,task *model.ClientBuildTask,source clientBuildSource,client *http.Client,folder string)(string,int64,error){
	if task==nil||task.Id==0||source.Size<=0||source.Size>maxClientInstallerSize ||
        (source.SHA256!="" && len(source.SHA256)!=64) ||
		(!strings.HasSuffix(task.Filename,".exe") && !strings.HasSuffix(task.Filename,".zip")) ||
		len(task.Filename)>240 || strings.ContainsAny(task.Filename,"/\\") {
		return "",0,errors.New("invalid client download information")
	}
	if err:=os.MkdirAll(folder,0700);err!=nil{return "",0,err}
	ctx,cancel:=context.WithTimeout(parent,4*time.Minute)
	defer cancel()
	request,err:=http.NewRequestWithContext(ctx,http.MethodGet,source.URL,nil)
	if err!=nil{return "",0,err}
	res,err:=client.Do(request)
	if err!=nil{return "",0,err}
	defer res.Body.Close()
	if res.StatusCode!=http.StatusOK{
		return "",0,fmt.Errorf("official client release returned HTTP %d",res.StatusCode)
	}
	tmp,err:=os.CreateTemp(folder,".client-build-*.tmp")
	if err!=nil{return "",0,err}
	tmpPath:=tmp.Name()
	defer os.Remove(tmpPath)
	hash:=sha256.New()
	count,copyErr:=io.Copy(io.MultiWriter(tmp,hash),io.LimitReader(res.Body,source.Size+1))
	if err:=tmp.Close();err!=nil{return "",0,err}
	if copyErr!=nil{return "",0,copyErr}
	if count!=source.Size{return "",0,fmt.Errorf("official client size mismatch: expected %d, got %d",source.Size,count)}
	digest:=hex.EncodeToString(hash.Sum(nil))
	if source.SHA256!="" && !strings.EqualFold(digest,source.SHA256){
        return "",0,errors.New("official client checksum does not match")
    }
    source.SHA256=digest
	if err:=ctx.Err();err!=nil{return "",0,err}
	if task.Platform=="windows-x64" || task.Platform=="windows-arm64" {
		output:=filepath.Join(folder,task.Filename)
		if err:=os.Rename(tmpPath,output);err!=nil{return "",0,err}
		if err:=os.Chmod(output,0600);err!=nil{return "",0,err}
		return digest,count,nil
	}
	return prepareClientArchive(task,source,tmpPath,folder)
}

func RecoverInterruptedClientBuilds(now int64)error{
	if DB==nil{return nil}
	return DB.Model(&model.ClientBuildTask{}).
		Where("status = ? AND updated_at <= ?", "building", time.Unix(now-600,0)).
		Updates(map[string]interface{}{
			"status":"failed", "error":"安装程序处理已中断，可重新提交任务",
			"finished_at":now,
		}).Error
}

func ProcessClientBuildQueue(limit int)(int,error){
    return processClientBuildQueueContext(context.Background(),limit)
}
func activeClientBuildClaim(tx *gorm.DB, task model.ClientBuildTask) *gorm.DB {
	return tx.Model(&model.ClientBuildTask{}).
		Where("id = ? AND status = ? AND started_at = ?", task.Id, "building", task.StartedAt)
}

func failClientBuildAttempt(task model.ClientBuildTask, cause error) error {
	return activeClientBuildClaim(DB, task).Updates(map[string]interface{}{
		"status": "failed", "error": utils.BoundedUTF8Text(cause.Error(), 500),
		"finished_at": time.Now().Unix(),
	}).Error
}

// Publish only the package belonging to the current claim. The conditional
// update locks the task row until the staged file has been moved into place.
func finishClientBuildAttempt(task model.ClientBuildTask, stage, digest string, size int64, buildErr error) (bool, error) {
	if buildErr != nil {
		return false, failClientBuildAttempt(task, buildErr)
	}
	checksum, err := model.ParseClientBuildDigest(digest)
	if err != nil {
		return false, failClientBuildAttempt(task, err)
	}
	var published bool
	var moveErr error
	err = DB.Transaction(func(tx *gorm.DB) error {
		result := activeClientBuildClaim(tx, task).Updates(map[string]interface{}{
			"status": "ready", "sha256": checksum, "bytes": size, "error": "",
			"finished_at": time.Now().Unix(),
		})
		if result.Error != nil { return result.Error }
		if result.RowsAffected != 1 { return nil }
		moveErr = os.Rename(filepath.Join(stage, task.Filename),
			filepath.Join(clientBuildTaskFolder(task.Id), task.Filename))
		if moveErr != nil { return moveErr }
		published = true
		return nil
	})
	if moveErr != nil {
		// The failed rename rolls back the ready status.
		return false, failClientBuildAttempt(task, moveErr)
	}
	return published && err == nil, err
}

func runClientBuildAttempt(ctx context.Context, task model.ClientBuildTask) (bool, error) {
	folder := clientBuildTaskFolder(task.Id)
	if err := os.MkdirAll(folder, 0700); err != nil {
		return false, failClientBuildAttempt(task, err)
	}
	stage, err := os.MkdirTemp(folder, ".attempt-")
	if err != nil { return false, failClientBuildAttempt(task, err) }
	defer os.RemoveAll(stage)

	workCtx, stopProgress := context.WithCancel(ctx)
	defer stopProgress()
	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-workCtx.Done():
				return
			case <-ticker.C:
				result := activeClientBuildClaim(DB.WithContext(workCtx), task).
					UpdateColumn("updated_at", time.Now())
				if result.Error != nil && workCtx.Err() == nil && Logger != nil {
					Logger.WithError(result.Error).Warn("client build progress update failed")
				}
				if result.Error != nil || result.RowsAffected == 0 {
					stopProgress()
					return
				}
			}
		}
	}()

	source, err := officialClientBuildSourceWithURL(workCtx, officialMetadataClient(), officialRustDeskReleasesURL, task.Platform, task.Version)
	var digest string
	var size int64
	if err == nil {
		digest, size, err = writeClientPackageInFolder(workCtx, &task, source, buildClientHTTP(), stage)
	}
	if err == nil { err = workCtx.Err() }
	stopProgress()
	<-progressDone
	return finishClientBuildAttempt(task, stage, digest, size, err)
}

func processClientBuildQueueContext(ctx context.Context, limit int) (int, error) {
	if DB == nil { return 0, nil }
	if err := ctx.Err(); err != nil { return 0, err }
	if err := RecoverInterruptedClientBuilds(time.Now().Unix()); err != nil { return 0, err }
	if limit < 1 || limit > 2 { limit = 1 }
	var queued []model.ClientBuildTask
	if err := DB.WithContext(ctx).Where("status = ?", "pending").Order("id ASC").Limit(limit).
		Find(&queued).Error; err != nil { return 0, err }
	complete := 0
	for _, task := range queued {
		if err := ctx.Err(); err != nil { return complete, err }
		task.StartedAt = time.Now().Unix()
		claim := DB.Model(&model.ClientBuildTask{}).Where("id = ? AND status = ?", task.Id, "pending").
			Updates(map[string]interface{}{"status": "building", "started_at": task.StartedAt})
		if claim.Error != nil { return complete, claim.Error }
		if claim.RowsAffected != 1 { continue }
		published, err := runClientBuildAttempt(ctx, task)
		if err != nil { return complete, err }
		if published { complete++ }
	}
	return complete, nil
}

var clientBuildWake = make(chan struct{}, 1)

func wakeClientBuildWorker() {
	select {
	case clientBuildWake <- struct{}{}:
	default:
	}
}

// A single-instance idle builder sleeps until a task is submitted.
// Shared-database deployments also check for tasks submitted by other instances.
func nextClientBuildDelay() (time.Duration, bool, error) {
	var pending model.ClientBuildTask
	err := DB.Select("id").Where("status = ?", "pending").Take(&pending).Error
	if err == nil {
		return 0, true, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, err
	}
	var earliest model.ClientBuildTask
    err = DB.Model(&model.ClientBuildTask{}).Select("id,updated_at").
        Where("status = ?", "building").Order("updated_at ASC").Take(&earliest).Error
    if errors.Is(err,gorm.ErrRecordNotFound){
        delay, scheduled := sharedDatabaseDeadline(0, false)
        return delay, scheduled, nil
    }
    if err!=nil{return 0,false,err}
    delay:=time.Until(time.Time(earliest.UpdatedAt).Add(601*time.Second))
	if delay < 0 {
		delay = 0
	}
	delay, scheduled := sharedDatabaseDeadline(delay, true)
	return delay, scheduled, nil
}

func StartClientBuildWorker(){
	launchServiceWorker(func(ctx context.Context) {
		for {
			if ctx.Err() != nil { return }
			if _, err := processClientBuildQueueContext(ctx,1); err != nil {
				if Logger != nil {
					Logger.WithError(err).Warn("client installer preparation failed")
				}
				if !waitForWorkContext(ctx, clientBuildWake, 10*time.Second, true) { return }
				continue
			}
			delay, scheduled, err := nextClientBuildDelay()
			if err != nil {
				if Logger != nil {
					Logger.WithError(err).Warn("client installer scheduling failed")
				}
				if !waitForWorkContext(ctx,clientBuildWake,10*time.Second,true) {return}
				continue
			}
			if !waitForWorkContext(ctx, clientBuildWake, delay, scheduled) { return }
		}
	})
}
