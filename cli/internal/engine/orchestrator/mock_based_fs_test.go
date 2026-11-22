package orchestrator

import (
	"os"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/mock"
)

// MockBasedFs is the testify mock of afero.Fs.
type MockBasedFs struct {
	mock.Mock
}

func (m *MockBasedFs) Create(name string) (afero.File, error) {
	args := m.Called(name)
	f, _ := args.Get(0).(afero.File)
	return f, args.Error(1)
}

func (m *MockBasedFs) Mkdir(name string, perm os.FileMode) error {
	return m.Called(name, perm).Error(0)
}

func (m *MockBasedFs) MkdirAll(path string, perm os.FileMode) error {
	return m.Called(path, perm).Error(0)
}

func (m *MockBasedFs) Open(name string) (afero.File, error) {
	args := m.Called(name)
	f, _ := args.Get(0).(afero.File)
	return f, args.Error(1)
}

func (m *MockBasedFs) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	args := m.Called(name, flag, perm)
	f, _ := args.Get(0).(afero.File)
	return f, args.Error(1)
}

func (m *MockBasedFs) Remove(name string) error {
	return m.Called(name).Error(0)
}

func (m *MockBasedFs) RemoveAll(path string) error {
	return m.Called(path).Error(0)
}

func (m *MockBasedFs) Rename(oldname, newname string) error {
	return m.Called(oldname, newname).Error(0)
}

func (m *MockBasedFs) Stat(name string) (os.FileInfo, error) {
	args := m.Called(name)
	info, _ := args.Get(0).(os.FileInfo)
	return info, args.Error(1)
}

func (m *MockBasedFs) Name() string {
	return m.Called().String(0)
}

func (m *MockBasedFs) Chmod(name string, mode os.FileMode) error {
	return m.Called(name, mode).Error(0)
}

func (m *MockBasedFs) Chown(name string, uid, gid int) error {
	return m.Called(name, uid, gid).Error(0)
}

func (m *MockBasedFs) Chtimes(name string, atime, mtime time.Time) error {
	return m.Called(name, atime, mtime).Error(0)
}
