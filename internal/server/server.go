package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/donatj/hookah/v4/internal/exec"
	"github.com/donatj/hookah/v4/internal/logging"
)

var ErrPathIsNotDir = errors.New("path is not a dir")
var validGhEvent = regexp.MustCompile(`^[a-z\d_]{1,30}$`)

// HookServer implements net/http.Handler
type HookServer struct {
	RootDir string

	Timeout  time.Duration
	ErrorLog exec.Logger
	InfoLog  exec.Logger

	DisablePrefix bool

	sync.Mutex
}

// ServerOption sets an option of the HookServer
type ServerOption func(*HookServer) error

// NewHookServer instantiates a new HookServer with some basic validation
// on the root directory
func NewHookServer(rootDir string, options ...ServerOption) (*HookServer, error) {
	absRootDir, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed converting server-root '%s' to an absolute path: %w", rootDir, err)
	}

	f, err := os.Open(absRootDir)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}

	if !fi.IsDir() {
		return nil, ErrPathIsNotDir
	}

	server := &HookServer{
		RootDir: absRootDir,
	}

	var errs error
	for _, option := range options {
		errs = errors.Join(errs, option(server))
	}

	return server, errs
}

// ServerExecTimeout configures the HookServer per-script execution timeout
func ServerExecTimeout(timeout time.Duration) ServerOption {
	return func(h *HookServer) error {
		h.Timeout = timeout
		return nil
	}
}

// ServerErrorLog configures the HookServer error logger
func ServerErrorLog(log exec.Logger) ServerOption {
	return func(h *HookServer) error {
		h.ErrorLog = log
		return nil
	}
}

// ServerInfoLog configures the HookServer info logger
func ServerInfoLog(log exec.Logger) ServerOption {
	return func(h *HookServer) error {
		h.InfoLog = log
		return nil
	}
}

// ServerDisablePrefix disables log prefixes on hook output
func ServerDisablePrefix(disable bool) ServerOption {
	return func(h *HookServer) error {
		h.DisablePrefix = disable
		return nil
	}
}

func (h *HookServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ghEvent := r.Header.Get("X-Github-Event")

	if !validGhEvent.MatchString(ghEvent) {
		http.Error(w, "Request requires valid X-Github-Event", http.StatusBadRequest)
		return
	}

	if ghEvent == "ping" {
		fmt.Fprintln(w, "pong")
		return
	}

	ghDelivery := r.Header.Get("X-GitHub-Delivery")
	if ghDelivery == "" {
		http.Error(w, "Request requires valid X-GitHub-Delivery", http.StatusBadRequest)
		return
	}

	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		log.Println(ghDelivery, "error reading request body:", err)
		return
	}
	buff := bytes.NewReader(b)

	basicHook := &HookJSON{}

	decoder := json.NewDecoder(buff)
	err = decoder.Decode(basicHook)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		log.Println(ghDelivery, "error decoding body JSON:", err)
		return
	}

	login := basicHook.Repository.Owner.GetLogin()
	repo := basicHook.Repository.Name
	if repo == "" || login == "" {
		msg := "Unexpected JSON HTTP Body"
		http.Error(w, msg, http.StatusBadRequest)
		log.Println(ghDelivery, msg)
		return
	}

	action := basicHook.Action

	fmt.Fprintf(w, "%s/%s", login, repo)

	execOpts := []exec.HookExecOption{exec.WithInfoLog(h.InfoLog), exec.WithErrorLog(h.ErrorLog)}

	if h.DisablePrefix {
		execOpts = append(execOpts, exec.WithStderr(os.Stderr))
	} else {
		execOpts = append(execOpts, exec.WithWriterFactory(func(stdout, stderr io.Writer, filePath string) (io.Writer, io.Writer) {
			relPath, err := filepath.Rel(h.RootDir, filePath)
			if err != nil {
				relPath = filePath
			}

			makePrefix := func(stream string) func() string {
				return func() string {
					return fmt.Sprintf("| %s %s %s/%s:%s %s (%s) > ",
						time.Now().Format("2006/01/02 15:04:05"),
						ghDelivery,
						login,
						repo,
						ghEvent,
						relPath,
						stream)
				}
			}

			wrappedStdout, wrappedStderr := logging.NewPrefixWriterPair(
				stdout,
				stderr,
				makePrefix("stdout"),
				makePrefix("stderr"),
			)

			return wrappedStdout, wrappedStderr
		}))
	}

	hook := exec.NewHookExec(h.RootDir, buff, execOpts...)

	go func() {
		h.Lock()
		defer h.Unlock()

		err := hook.Exec(login, repo, ghEvent, action, h.Timeout,
			"GITHUB_DELIVERY="+ghDelivery,
			"GITHUB_LOGIN="+login,
			"GITHUB_REPO="+repo,
			"GITHUB_EVENT="+ghEvent,
			"GITHUB_ACTION="+action,
			"HOOKAH_SERVER_ROOT="+h.RootDir,
		)
		if err != nil && h.ErrorLog != nil {
			h.ErrorLog.Printf("%s - %s/%s:%s - '%s'", ghDelivery, login, repo, ghEvent, err)
		}
	}()
}

// HookUserJSON exists because some hooks use Login, some use Name
// - it's horribly inconsistent and a bad flaw on GitHubs part
type HookUserJSON struct {
	Login string `json:"login"`
	Name  string `json:"name"`
}

// GetLogin is used to get the login from the data github decided to pass today
func (h *HookUserJSON) GetLogin() string {
	if h.Login != "" {
		return h.Login
	}

	return h.Name
}

// HookJSON represents the minimum body we need to parse
type HookJSON struct {
	Action     string `json:"action,omitempty"`
	Repository struct {
		Name  string       `json:"name"`
		Owner HookUserJSON `json:"owner"`
	} `json:"repository"`
	Sender HookUserJSON `json:"sender"`
}
