package main

import (
	"fmt"
	"net"
	"testing"
)

// 上传服务改成了「点扫码上传才启动」，这里锁住这条行为：
// 没有点击时不该占端口；点了才起；关掉就释放。
func TestUploadServerStartsOnDemand(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	if a.up != nil {
		t.Fatal("刚初始化完不该有上传服务（启动时不再自动开启）")
	}
	if s := a.GetUploadSession(); s.Running {
		t.Fatal("未点击扫码上传时，总状态应为未运行")
	}

	folder, err := a.CreateFolder(t.TempDir(), "手机相册")
	if err != nil {
		t.Fatal(err)
	}

	s, err := a.StartUploadForDir(folder.ID)
	if err != nil {
		t.Fatalf("点扫码上传应该能把服务拉起来: %v", err)
	}
	if !s.Running || s.URL == "" {
		t.Fatalf("服务应已运行并给出二维码地址，得到 %+v", s)
	}
	if a.up == nil {
		t.Fatal("StartUploadForDir 之后 a.up 不该为 nil")
	}

	if _, err := a.StopUpload(); err != nil {
		t.Fatalf("关闭上传服务: %v", err)
	}
	if a.up != nil {
		t.Fatal("StopUpload 之后服务应已停止")
	}
	if s := a.GetUploadSession(); s.Running {
		t.Fatal("关闭后总状态应为未运行")
	}

	// 关掉之后还能再开，说明是可反复开关的
	if _, err := a.StartUploadForDir(folder.ID); err != nil {
		t.Fatalf("关闭后重新开启: %v", err)
	}
	if a.up == nil {
		t.Fatal("重新开启失败")
	}
	a.stopUpload()
}

// 关闭服务必须把端口还回去。以前 stopUpload 只调 srv.Shutdown，而 Serve 还在
// goroutine 里没跑到 trackListener 时 Shutdown 不认这个 listener，端口会一直挂着——
// 界面显示「已关闭」、手机却还能连上。快速开关 20 次来压这个竞态。
func TestStopUploadReleasesPort(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	folder, err := a.CreateFolder(t.TempDir(), "手机相册")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		s, err := a.StartUploadForDir(folder.ID)
		if err != nil {
			t.Fatalf("第 %d 次开启: %v", i, err)
		}
		port := s.Port
		if _, err := a.StopUpload(); err != nil {
			t.Fatalf("第 %d 次关闭: %v", i, err)
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
		if err != nil {
			t.Fatalf("第 %d 次关闭后端口 %d 仍被占用: %v", i, port, err)
		}
		ln.Close()
	}
}
