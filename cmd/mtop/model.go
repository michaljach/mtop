package main

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type (
	sysMsg    SystemSnapshot
	gpuMsg    struct{ gpu *GPUStat }
	dockerMsg struct{ docker *DockerSnapshot }
	procsMsg  []Proc
)

type model struct {
	interval time.Duration
	demo     bool
	width    int
	height   int

	collector *systemCollector
	procColl  *procCollector
	sys       *SystemSnapshot
	gpu       *GPUStat
	docker    *DockerSnapshot
	procs     []Proc
	hideProcs bool
}

func newModel(interval time.Duration, demo bool) model {
	m := model{interval: interval, demo: demo, width: 80}
	if demo {
		v := demoView()
		m.sys, m.gpu, m.docker, m.procs = v.sys, v.gpu, v.docker, v.procs
	} else {
		m.collector = newSystemCollector()
		m.procColl = newProcCollector()
	}
	return m
}

// Each source polls on its own loop so a slow `docker stats` never stalls the rest.
func (m model) Init() tea.Cmd {
	if m.demo {
		return nil
	}
	return tea.Batch(m.pollSystem(0), m.pollGPU(0), m.pollDocker(0), m.pollProcs(m.interval))
}

func after(d time.Duration, f func() tea.Msg) tea.Cmd {
	if d == 0 {
		return f
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return f() })
}

func (m model) pollSystem(d time.Duration) tea.Cmd {
	c := m.collector
	return after(d, func() tea.Msg { return sysMsg(c.collect()) })
}

func (m model) pollGPU(d time.Duration) tea.Cmd {
	return after(d, func() tea.Msg { return gpuMsg{collectGPU()} })
}

func (m model) pollDocker(d time.Duration) tea.Cmd {
	return after(d, func() tea.Msg { return dockerMsg{collectDocker()} })
}

func (m model) pollProcs(d time.Duration) tea.Cmd {
	c := m.procColl
	return after(d, func() tea.Msg { return procsMsg(c.collect()) })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return m, tea.Quit
		case "h":
			m.hideProcs = !m.hideProcs
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case procsMsg:
		m.procs = msg
		return m, m.pollProcs(m.interval)
	case sysMsg:
		s := SystemSnapshot(msg)
		m.sys = &s
		return m, m.pollSystem(m.interval)
	case gpuMsg:
		m.gpu = msg.gpu
		if msg.gpu == nil {
			return m, nil // no NVIDIA GPU; stop polling
		}
		return m, m.pollGPU(m.interval)
	case dockerMsg:
		m.docker = msg.docker
		if msg.docker == nil {
			return m, nil // docker not installed; stop polling
		}
		return m, m.pollDocker(m.interval)
	}
	return m, nil
}

func (m model) View() string {
	status := "live"
	if m.demo {
		status = "demo"
	}
	return render(view{width: m.width, height: m.height, procs: m.procs, hideProcs: m.hideProcs, interval: m.interval, status: status, sys: m.sys, gpu: m.gpu, docker: m.docker})
}
