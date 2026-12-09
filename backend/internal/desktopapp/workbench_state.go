package desktopapp

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
)

const workbenchStateFile = "workbench-state.json"

// workbenchState 是工作台窗口的本地偏好，与浮球专用的 ui-state.json 分离。
type workbenchState struct {
	SidebarCollapsed bool `json:"sidebarCollapsed"`
}

func loadWorkbenchState(path string) (workbenchState, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return workbenchState{}, false, nil
	}
	if err != nil {
		return workbenchState{}, false, err
	}

	var state workbenchState
	if err := json.Unmarshal(data, &state); err != nil {
		return workbenchState{}, false, err
	}
	return state, true, nil
}

func saveWorkbenchState(path string, state workbenchState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// initialWorkbenchCollapsed 读取数据目录下的侧栏偏好；读取失败按展开处理并记录。
func initialWorkbenchCollapsed(dataDir string) bool {
	state, ok, err := loadWorkbenchState(filepath.Join(dataDir, workbenchStateFile))
	if err != nil {
		log.Printf("load workbench state: %v", err)
		return false
	}
	return ok && state.SidebarCollapsed
}

// workbenchStateSaver 串行化侧栏偏好落盘并按最新值合并：快速连续切换
// （如双击折叠按钮）最终写入的一定是最后一次状态，避免并发乱序覆盖。
type workbenchStateSaver struct {
	path string
	ch   chan bool
}

func newWorkbenchStateSaver(path string) *workbenchStateSaver {
	s := &workbenchStateSaver{path: path, ch: make(chan bool, 1)}
	go s.loop()
	return s
}

func (s *workbenchStateSaver) Save(collapsed bool) {
	for {
		select {
		case s.ch <- collapsed:
			return
		default:
			select {
			case <-s.ch:
			default:
			}
		}
	}
}

func (s *workbenchStateSaver) loop() {
	for collapsed := range s.ch {
	drain:
		for {
			select {
			case next := <-s.ch:
				collapsed = next
			default:
				break drain
			}
		}
		state := workbenchState{SidebarCollapsed: collapsed}
		if err := saveWorkbenchState(s.path, state); err != nil {
			log.Printf("save workbench state: %v", err)
		}
	}
}
