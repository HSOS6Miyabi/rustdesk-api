package service

import (
    "crypto/sha256"
    "encoding/hex"
    "errors"
    "os"
    "path/filepath"
    "testing"
    "time"

    "github.com/lejianwen/rustdesk-api/v2/model"
)

func TestClientBuildHeartbeatProtectsLongTask(t *testing.T){
    cleanup:=setupGroupDB(t)
    defer cleanup()
    if err:=DB.AutoMigrate(&model.ClientBuildTask{});err!=nil{t.Fatal(err)}
    now:=time.Now().UTC()
    task:=&model.ClientBuildTask{Status:"building",StartedAt:now.Add(-25*time.Minute).Unix(),Filename:"test.exe"}
    if err:=DB.Create(task).Error;err!=nil{t.Fatal(err)}
    if err:=RecoverInterruptedClientBuilds(now.Unix());err!=nil{t.Fatal(err)}
    var status model.ClientBuildTask
    if err:=DB.First(&status,task.Id).Error;err!=nil{t.Fatal(err)}
    if status.Status!="building"{t.Fatalf("active long-running task was cancelled: %q",status.Status)}
    expired:=now.Add(-12*time.Minute)
    if err:=DB.Model(task).UpdateColumn("updated_at",expired).Error;err!=nil{t.Fatal(err)}
    if err:=RecoverInterruptedClientBuilds(now.Unix());err!=nil{t.Fatal(err)}
    if err:=DB.First(&status,task.Id).Error;err!=nil{t.Fatal(err)}
    if status.Status!="failed"{t.Fatalf("abandoned task was not recovered: %q",status.Status)}
}

func TestClientBuildAttemptPublishesOnlyCurrentPackage(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.ClientBuildTask{}); err != nil { t.Fatal(err) }
	t.Setenv("RUSTDESK_CLIENT_BUILD_DIR", t.TempDir())
	now := time.Now().Unix()
	task := model.ClientBuildTask{Status: "building", StartedAt: now-900, Filename: "installer.exe"}
	if err := DB.Create(&task).Error; err != nil { t.Fatal(err) }
	old := task
	folder := clientBuildTaskFolder(task.Id)
	if err := os.MkdirAll(folder, 0700); err != nil { t.Fatal(err) }
	oldStage, err := os.MkdirTemp(folder, ".attempt-")
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(oldStage, task.Filename), []byte("old attempt"), 0600); err != nil { t.Fatal(err) }
	if err := DB.Model(&task).UpdateColumn("updated_at", time.Unix(now-900, 0)).Error; err != nil { t.Fatal(err) }
	if err := RecoverInterruptedClientBuilds(now); err != nil { t.Fatal(err) }
	if err := RetryClientBuild(task.Id); err != nil { t.Fatal(err) }
	if err := DB.Model(&task).Updates(map[string]interface{}{"status": "building", "started_at": now}).Error; err != nil { t.Fatal(err) }
	task.StartedAt = now
	newStage, err := os.MkdirTemp(folder, ".attempt-")
	if err != nil { t.Fatal(err) }
	body := []byte("current attempt")
	if err := os.WriteFile(filepath.Join(newStage, task.Filename), body, 0600); err != nil { t.Fatal(err) }
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	if result := activeClientBuildClaim(DB, old).UpdateColumn("updated_at", time.Now()); result.Error != nil || result.RowsAffected != 0 {
		t.Fatalf("obsolete progress update: %d %v", result.RowsAffected, result.Error)
	}
	if published, err := finishClientBuildAttempt(old, oldStage, digest, int64(len(body)), nil); err != nil || published {
		t.Fatalf("obsolete attempt published: %v %v", published, err)
	}
	if _, err := os.Stat(filepath.Join(folder, task.Filename)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("obsolete package present: %v", err)
	}
	if err := failClientBuildAttempt(old, errors.New("obsolete failure")); err != nil { t.Fatal(err) }
	if published, err := finishClientBuildAttempt(task, newStage, digest, int64(len(body)), nil); err != nil || !published {
		t.Fatalf("current attempt failed: %v %v", published, err)
	}
	file, _, size, err := OpenVerifiedClientBuild(task.Id)
	if err != nil { t.Fatal(err) }
	defer file.Close()
	if size != int64(len(body)) { t.Fatalf("package size %d", size) }
	stored, err := os.ReadFile(filepath.Join(folder, task.Filename))
	if err != nil || string(stored) != string(body) { t.Fatalf("package contents: %q %v", stored, err) }
}

func TestClientBuildFailedPublicationRecordsFailure(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.ClientBuildTask{}); err != nil { t.Fatal(err) }
	t.Setenv("RUSTDESK_CLIENT_BUILD_DIR", t.TempDir())
	task := model.ClientBuildTask{Status: "building", StartedAt: time.Now().Unix(), Filename: "installer.exe"}
	if err := DB.Create(&task).Error; err != nil { t.Fatal(err) }
	if published, err := finishClientBuildAttempt(task, t.TempDir(), hex.EncodeToString(make([]byte, sha256.Size)), 1, nil); err != nil || published {
		t.Fatalf("missing file published: %v %v", published, err)
	}
	var saved model.ClientBuildTask
	if err := DB.First(&saved, task.Id).Error; err != nil { t.Fatal(err) }
	if saved.Status != "failed" || saved.Error == "" || saved.Bytes != 0 || len(saved.Sha256) != 0 {
		t.Fatalf("failed package publication left inconsistent state: %+v", saved)
	}
}
