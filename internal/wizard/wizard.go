// TODO: Three improvements:
// 
// * Selection options, allowing the user to specify what integration level they
//   want: which shells to integrate for & whether they want key binding support.
// * Idempotent: if some part of the setup is already there, do the rest.
 
package wizard

import (
	"fmt"
	"runtime"
	"path/filepath"
	"os"
	"io"
	"os/signal"
	"syscall"
	
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	
	"github.com/bnuredini/pathsurfer/scripts"
	"github.com/bnuredini/pathsurfer/internal/uiutil"
)

var binaryInstallPath string
var currentBinaryPath string

var fishConfigDirPath string
var fishFunctionPath string
var fishKeybindingsPath string

var shellFunctionPath string
var bashrcPath string
var zshrcPath string
var shellRcString string

type shell int

const (
	ShellBash shell = iota
	ShellZsh
	ShellFish
)

type step int

const (
	StepInstallBinary = iota
	StepIntegrateShells
	StepAskForKeybindings
	StepShellsWithKeybindings
)

type model struct {
	currentStep step
	shouldInstallBinary bool
	shellsToIntegrate []shell
	setKeybindings bool
	shellsWithKeybindings []shell
	shouldQuit bool
}

var StyleSelected = tcell.StyleDefault.Background(color.DarkBlue).Foreground(color.White)

func init() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("Failed to access the user's home directory\n")
		os.Exit(1)
	}
	
	binaryInstallPath = filepath.Join(home, ".local", "bin", "pathsurfer")
	currentBinaryPath, err = os.Executable()
	if err != nil {
		panic(err)
	}
	
	fishConfigDirPath = filepath.Join(home, ".config", "fish", "conf.d")
	fishFunctionPath = filepath.Join(fishConfigDirPath, "psurf.fish")
	fishKeybindingsPath = filepath.Join(fishConfigDirPath, "psurf_keybindings.fish")
	
	shellFunctionPath = filepath.Join(home, ".local", "share", "pathsurfer", "functions", "psurf.sh")
	
	bashrcPath = filepath.Join(home, ".bashrc")
	zshrcPath = filepath.Join(home, ".zshrc")

	shellRcString = fmt.Sprintf("\n# Load the psurf shell function\n source %v\n", shellFunctionPath)
}

func Start() error {
	screen, err := tcell.NewScreen()
	if err != nil {
		fmt.Printf("Couldn't create screen: %v\n", err)
		os.Exit(1)
	}
	if err = screen.Init(); err != nil {
		fmt.Printf("Couldn't initialize screen: %v\n", err)
		os.Exit(1)
	}
	
	screen.SetTitle("pathsurfer: wizard")
	screen.Clear()
	defer screen.Fini()

	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signalChan

		screen.Fini()
		os.Exit(0)
	}()
	
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("%v", r)
		}

		screen.Fini()
	}()
	
	m := model{}
	
	running := true
	for running {
		event := <-screen.EventQ()

		switch event := event.(type) {
		case *tcell.EventResize:
			render(m, screen)
		case *tcell.EventKey:
			m = handleKeyPress(m, event)
			if m.shouldQuit {
				screen.Fini()
				os.Exit(0)
			}
			
			render(m, screen)
		}
	}
	
	switch runtime.GOOS {
	case "darwin":
		err = darwinWizard()
	case "linux":
		// TODO: Wizard support for Linux.
	case "windows":
		// TODO: Wizard support for Windows.
	default:
		fmt.Printf("Cannot run the wizard: failed to detect operating system.")
		os.Exit(1)
	}
	
	if err != nil {
		os.Exit(1)
	} else {
		os.Exit(0)
	}
	
	return nil
}

func darwinWizard() error {
	err := integrateFish()
 	if err != nil {
  		fmt.Printf("Failed to integrate fish\n\t%v", err)
	} else {
		fmt.Println(" [x] Integrated fish")
	}
	
	err = writeShellFunction()
 	if err != nil {
  		fmt.Printf("Failed to integrate fish\n\t%v", err)
	} else {
		fmt.Printf(" [x] Wrote %v\n", shellFunctionPath)
	}
	
	bashrcFile, err := os.OpenFile(bashrcPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("Failed to open %v: %q\n", bashrcPath, err)
	} else {
		_, err := bashrcFile.Write([]byte(shellRcString))
		if err != nil {
			fmt.Printf("Failed to write to %v: %q\n", bashrcFile, err)
		} else {
			fmt.Println(" [x] Integrated bash")
		}
	
		defer bashrcFile.Close()
	}
	
	zshrcFile, err := os.OpenFile(zshrcPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("Failed to open %v: %q\n", zshrcPath, err)
	} else {
		_, err := zshrcFile.Write([]byte(shellRcString))
		if err != nil {
			fmt.Printf("Failed to write to %v: %q\n", zshrcFile, err)
		} else {
			fmt.Printf(" [x] Integrated zsh\n")
		}

		defer zshrcFile.Close()
	}
	
	binaryInstallDirPath := filepath.Dir(binaryInstallPath)
	if err := os.MkdirAll(binaryInstallDirPath, 0755); err != nil {
		fmt.Printf("Failed to install the binary at %q: %v\n", binaryInstallDirPath, err)
		os.Exit(1)
	} else {
		if err = os.Rename(currentBinaryPath, binaryInstallPath); err != nil {
			fmt.Printf("Failed to move the binary to %q: %v", binaryInstallPath, err)
		} else {
			fmt.Printf(" [x] Installed %v\n", binaryInstallPath)
		}
	}

	return nil
}

// TODO: Truncate so we don't leave garbage behind when the new content is shorter.
func integrateFish() error {
	if err := os.MkdirAll(fishConfigDirPath, 0755); err != nil {
		return fmt.Errorf("Failed to create %q: %v", fishConfigDirPath, err)
	}
	
	fishFunctionFile, err := os.OpenFile(fishFunctionPath, os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("Failed to open %q: %v\n", fishFunctionPath, err)
	}
	defer fishFunctionFile.Close()

	fishFileFromFS, err := scripts.Files.Open("psurf.fish")
	if err != nil {
		return fmt.Errorf("Failed open psurf.fish: %v\n", err)
	}
	defer fishFileFromFS.Close()

	_, err = io.Copy(fishFunctionFile, fishFileFromFS)
	if err != nil {
		return fmt.Errorf("Failed to write to %q: %v\n", fishFunctionPath, err)
	}
	
	return nil
}

// Writes the shell function referenced in .bashrc and .zshrc for integrating
// with those two shells.
func writeShellFunction() error {
	shellFunctionDirPath := filepath.Dir(shellFunctionPath)
	if err := os.MkdirAll(shellFunctionDirPath, 0755); err != nil {
		return fmt.Errorf("Failed to create %q: %v", shellFunctionDirPath, err)
	}

	shellFunctionFromFS, err := scripts.Files.Open("psurf.sh")
	if err != nil {
		return fmt.Errorf("Failed to read psurf.sh: %v\n", err)
	}
	defer shellFunctionFromFS.Close()
	
	shellFunctionFile, err := os.OpenFile(shellFunctionPath, os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("Failed to open %q: %v\n", shellFunctionDirPath, err)
	}
	defer shellFunctionFile.Close()
	
	if _, err = io.Copy(shellFunctionFile, shellFunctionFromFS); err != nil {
		return fmt.Errorf("Failed to write to %q: %v\n", shellFunctionDirPath, err)
	}

	return nil
}

func render(m model, screen tcell.Screen) {
	switch m.currentStep {
	case StepInstallBinary:
		uiutil.DrawFullLine(screen, 1, "Install pathsurfer to ~/.local/bin? (Press <-/-> to switch between options, enter to continue.)", tcell.StyleDefault)
		
		var yesStyle tcell.Style
		var noStyle tcell.Style
		
		if m.shouldInstallBinary {
			yesStyle = tcell.StyleDefault.Background(color.DarkBlue).Foreground(color.White)
			noStyle = tcell.StyleDefault
		} else {
			yesStyle = tcell.StyleDefault
			noStyle = tcell.StyleDefault.Background(color.DarkBlue).Foreground(color.White)
		}
		
		uiutil.DrawText(screen, 2, 3, "Yes", yesStyle)
		uiutil.DrawText(screen, 6, 3, "/", tcell.StyleDefault)
		uiutil.DrawText(screen, 8, 3, "No", noStyle)
	case StepIntegrateShells:
		// 
		// Where I left off:
		// 
		// * Render the list.
		// * Handle the other key events.
		// * Consider creating better helper functions for drawing.
		// * Render the welcome message.
		// 
		uiutil.DrawFullLine(screen, 6, "Which shells you do want to integrate with? (Press space to select/deselect, enter to continue.)", tcell.StyleDefault)
	case StepAskForKeybindings:
		uiutil.DrawFullLine(screen, 3, "Do you want to bind CTRL+o to open pathsurfer?", tcell.StyleDefault)
	case StepShellsWithKeybindings:
		uiutil.DrawFullLine(screen, 4, "For which shells you do want to enable keybinding for? (Press space to select/deselect, enter to continue.)", tcell.StyleDefault)
	}

	screen.Show()
}

func handleKeyPress(m model, event *tcell.EventKey) model {
	if event.Key() == tcell.KeyCtrlC {
		m.shouldQuit = true
		return m
	}
	
	switch m.currentStep {
		case StepInstallBinary:
			switch event.Key() {
				case tcell.KeyEnter:
					m.currentStep++
				case tcell.KeyLeft, tcell.KeyRight, tcell.KeyTAB:
					m.shouldInstallBinary = !m.shouldInstallBinary
		case StepIntegrateShells:
			switch event.Key() {
				case tcell.KeyEnter:
					m.currentStep++
			}
		case StepAskForKeybindings:
		case StepShellsWithKeybindings:
		}
	}

	return m
}
