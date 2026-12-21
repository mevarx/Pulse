//go:build !windows

package term

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"syscall"

	xterm "golang.org/x/term"
)

type platformTTY struct {
	in  *os.File
	out *os.File

	mu       sync.Mutex
	oldState *xterm.State
}

func newPlatformTTY(in, out *os.File) *platformTTY {
	return &platformTTY{in: in, out: out}
}

func (p *platformTTY) isTTY() bool {
	if p == nil {
		return false
	}
	inOK := p.in != nil && xterm.IsTerminal(int(p.in.Fd()))
	outOK := p.out != nil && xterm.IsTerminal(int(p.out.Fd()))
	return inOK && outOK
}

func (p *platformTTY) enterRaw() error {
	if p == nil || p.in == nil {
		return nil
	}
	fd := int(p.in.Fd())
	if !xterm.IsTerminal(fd) {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.oldState != nil {
		return nil
	}
	state, err := xterm.MakeRaw(fd)
	if err != nil {
		return err
	}
	p.oldState = state
	return nil
}

func (p *platformTTY) restore() error {
	if p == nil || p.in == nil {
		return nil
	}

	p.mu.Lock()
	state := p.oldState
	p.oldState = nil
	p.mu.Unlock()

	if state == nil {
		return nil
	}
	return xterm.Restore(int(p.in.Fd()), state)
}

func (p *platformTTY) size() (int, int, error) {
	if p == nil {
		return 0, 0, errors.New("term: no TTY file")
	}
	if p.out != nil {
		if w, h, err := xterm.GetSize(int(p.out.Fd())); err == nil {
			return w, h, nil
		}
	}
	if p.in != nil {
		if w, h, err := xterm.GetSize(int(p.in.Fd())); err == nil {
			return w, h, nil
		}
	}
	return 0, 0, errors.New("term: unable to determine terminal size")
}

func (p *platformTTY) watchResize(notify func(ResizeEvent), done <-chan struct{}) {
	if p == nil || notify == nil {
		return
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGWINCH)

	go func() {
		defer signal.Stop(sigCh)
		for {
			select {
			case <-done:
				return
			case <-sigCh:
				if w, h, err := p.size(); err == nil && w > 0 && h > 0 {
					notify(ResizeEvent{Width: w, Height: h})
				}
			}
		}
	}()
}
