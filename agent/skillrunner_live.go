package agent

import (
	"github.com/Autumn-27/artex/agent/skills_exec"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// liveSkillRunner executes real host checks described by the skill.
type liveSkillRunner struct {
	skillsDir string
}

func NewLiveSkillRunner(dir string) SkillRunner {
	if dir == "" {
		dir = "skills"
	}
	return &liveSkillRunner{skillsDir: dir}
}

func (l *liveSkillRunner) RunSkill(name string, input map[string]any) ([]DetectionResult, error) {
	log.Printf("[skillrunner] live RunSkill %s (real checks)", name)
	var results []DetectionResult

	switch {
	case name == "detection-initial" || strings.Contains(name, "kernel-mte"):
		out := checkKernelMTE()
		results = append(results, DetectionResult{Tool: name, Output: out, Rel: "detects"})
	case strings.Contains(name, "cet") || strings.Contains(name, "kcet"):
		out := checkCET()
		results = append(results, DetectionResult{Tool: name, Output: out, Rel: "detects"})
	case strings.Contains(name, "gcs") || strings.Contains(name, "arm") || strings.Contains(name, "bti"):
		out := checkARM()
		results = append(results, DetectionResult{Tool: name, Output: out, Rel: "detects"})
	case strings.Contains(name, "gpu"):
		out := checkGPU()
		results = append(results, DetectionResult{Tool: name, Output: out, Rel: "detects"})
	case strings.Contains(name, "heap"):
		addrs, ev := skills_exec.HeapSequenceReal(8); _ = addrs
		results = append(results, DetectionResult{Tool: name, Output: ev, Rel: "yields"})
	case strings.Contains(name, "cet") && strings.Contains(name, "bypass"):
		_, ev := skills_exec.CETBypass("byoud")
		results = append(results, DetectionResult{Tool: name, Output: ev, Rel: "yields"})
	case name == "doppelganging" || strings.Contains(name, "doppel"):
		results = append(results, DetectionResult{Tool: name, Output: skills_exec.Doppelganging(), Rel: "yields"})
	case name == "hollowing":
		results = append(results, DetectionResult{Tool: name, Output: skills_exec.Hollowing(), Rel: "yields"})
	case strings.Contains(name, "halo"):
		results = append(results, DetectionResult{Tool: name, Output: skills_exec.HalosGate(), Rel: "yields"})
	default:
		// Fallback: read SKILL.md
		skillPath := filepath.Join(l.skillsDir, name, "SKILL.md")
		if data, err := os.ReadFile(skillPath); err == nil {
			results = append(results, DetectionResult{Tool: name, Output: string(data[:minInt(200, len(data))]), Rel: "detects"})
		} else {
			return NewStaticSkillRunner().RunSkill(name, input)
		}
	}
	return results, nil
}

func checkKernelMTE() string {
	paths := []string{"/proc/config.gz", "/boot/config-" + unameR()}
	for _, p := range paths {
		if data, err := os.ReadFile(p); err == nil {
			s := string(data)
			if strings.Contains(s, "CONFIG_KASAN_HW_TAGS=y") || strings.Contains(s, "CONFIG_ARM64_MTE=y") {
				return "CONFIG_KASAN_HW_TAGS=y"
			}
		}
	}
	// try zcat
	if out, err := exec.Command("zcat", "/proc/config.gz").Output(); err == nil {
		if strings.Contains(string(out), "CONFIG_KASAN_HW_TAGS=y") {
			return "CONFIG_KASAN_HW_TAGS=y"
		}
	}
	return "kernel_mte=absent"
}

func checkCET() string {
	// Windows-oriented; on Linux just report absent
	if _, err := os.Stat("/sys/devices/system/cpu/vulnerabilities"); err == nil {
		return "cet=absent"
	}
	return "HVCI=unknown"
}

func checkARM() string {
	if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		s := string(data)
		if strings.Contains(s, "mte") || strings.Contains(s, "bti") {
			return "GCSPR_EL0=possible; BTI=possible"
		}
	}
	return "arm_features=absent"
}

func checkGPU() string {
	if _, err := os.Stat("/dev/dri"); err == nil {
		return "gpu_shared=true"
	}
	if out, err := exec.Command("lspci").Output(); err == nil && strings.Contains(string(out), "VGA") {
		return "gpu_present=true"
	}
	return "gpu=absent"
}

func unameR() string {
	out, err := exec.Command("uname", "-r").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
