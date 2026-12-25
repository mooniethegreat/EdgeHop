package link

import "fmt"

// Status uses the same device names and direction on both machines.
type Panel struct {
	Title, Detail, Hint, Action string
}

func (s State) Panel(mac bool) Panel {
	here, there, edge := "PC", "Mac", "left"
	if mac {
		here, there, edge = "Mac", "PC", "right"
	}
	p := Panel{Title: "1   Connect to " + there, Detail: s.Message, Hint: "Enter the Mac address on this PC."}
	if mac {
		p.Hint = "On the PC, enter the Mac address shown here."
	}
	if s.Paired {
		p.Title = "Waiting for " + there
		p.Hint = "Keep EdgeHop open on both computers."
	}
	if s.Paused {
		return Panel{Title: "Sharing paused", Detail: "Both keyboards and mice stay on their own screens.", Hint: "Resume sharing to reconnect."}
	}
	if s.Pending != nil {
		p.Title = "2   Match PIN    " + s.Pending.Code
		p.Detail = "Check both screens. Approve only if the PINs match."
		p.Hint = "Approve on this " + here + " and on the " + there + "."
		if s.Theirs {
			p.Hint = there + " approved. Your turn on this " + here + "."
		}
		if s.Mine {
			p.Detail = here + " approved. Waiting for " + there + "."
			p.Hint = "On the " + there + ", click Approve PIN."
		}
		return p
	}
	if s.Live == nil {
		return p
	}
	p = Panel{"Ready  ·  Both local", "Move off the " + edge + " edge or click Control " + there + ".", "Ctrl + Alt + Esc returns control.", "Control " + there}
	if mac {
		p.Hint = "Control + Option + Esc returns control."
	}
	switch s.Live.Mode() {
	case Requesting:
		p.Title = "Checking " + there + " cursor…"
		p.Detail = "Input stays here until the cursor responds."
		p.Action = "Cancel"
	case Sending:
		p.Title = here + " controls " + there
		p.Detail = fmt.Sprintf("%s confirmed the cursor   ·   %d moves received", there, s.Live.confirmed.Load())
		p.Action = "Return here"
	case Receiving:
		p.Title = there + " controls " + here
		p.Detail = fmt.Sprintf("Receiving from %s   ·   %d moves", there, s.Live.Moves())
		p.Action = "Take back"
		p.Hint = "Click Take back to end this session."
	default:
		if s.Live.Failed() {
			p.Title = "Could not move the cursor"
			p.Detail = "Check Mac Accessibility and try again."
		}
	}
	return p
}
