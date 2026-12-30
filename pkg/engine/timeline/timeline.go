package timeline

import (
	"math"
)

// EvaluateTimelineProgress computes the normalized progress [0, 1] of an overall timeline.
func EvaluateTimelineProgress(timeSec, duration float64, loopMode string) (progress float64, cycle int, isReverse bool) {
	if math.IsNaN(timeSec) || math.IsInf(timeSec, 0) || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || timeSec <= 0 {
		return 0, 0, false
	}

	switch loopMode {
	case "once":
		if timeSec >= duration {
			return 1.0, 0, false
		}
		return timeSec / duration, 0, false

	case "pingpong":
		q := math.Floor(timeSec / duration)
		rem := math.Mod(timeSec, duration) / duration
		if rem < 0 {
			rem = 0
		} else if rem > 1 {
			rem = 1
		}
		isOdd := math.Mod(q, 2) >= 1
		cycles := clampCycleInt(q)
		if isOdd {
			return 1.0 - rem, cycles, true
		}
		return rem, cycles, false

	case "loop":
		fallthrough
	default:
		q := math.Floor(timeSec / duration)
		rem := math.Mod(timeSec, duration) / duration
		if rem < 0 {
			rem = 0
		} else if rem > 1 {
			rem = 1
		}
		return rem, clampCycleInt(q), false
	}
}

func clampCycleInt(q float64) int {
	if math.IsNaN(q) || q <= 0 {
		return 0
	}
	const maxSafe = float64(1 << 52)
	if q >= maxSafe {
		return int(maxSafe)
	}
	return int(q)
}

// EvaluateCycle computes cycle progress [0, 1] for an effect with start delay, active duration, and end pause.
func EvaluateCycle(timeSec, startDelay, dur, endDelay float64, playbackMode string) (progress float64, active bool) {
	if math.IsNaN(timeSec) || math.IsInf(timeSec, 0) ||
		math.IsNaN(startDelay) || math.IsInf(startDelay, 0) ||
		math.IsNaN(dur) || math.IsInf(dur, 0) ||
		math.IsNaN(endDelay) || math.IsInf(endDelay, 0) ||
		dur <= 0 {
		return 0, false
	}
	if timeSec < startDelay {
		return 0, false
	}

	localTime := timeSec - startDelay
	totalCycle := dur + endDelay
	if totalCycle <= 0 || math.IsInf(totalCycle, 0) {
		return 0, false
	}

	if playbackMode == "static" {
		return 1.0, true
	}

	if playbackMode == "once" {
		if localTime >= dur {
			return 1.0, false
		}
		return localTime / dur, true
	}

	q := math.Floor(localTime / totalCycle)
	tInCycle := math.Mod(localTime, totalCycle)
	isPingPongRev := (playbackMode == "pingpong") && (math.Mod(q, 2) >= 1)

	if tInCycle <= dur {
		rawP := tInCycle / dur
		if rawP < 0 {
			rawP = 0
		} else if rawP > 1 {
			rawP = 1
		}
		if isPingPongRev {
			return 1.0 - rawP, true
		}
		return rawP, true
	}

	// In endDelay pause
	if isPingPongRev {
		return 0.0, false
	}
	return 1.0, false
}
