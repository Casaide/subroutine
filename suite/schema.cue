// A test file: the routine to rehearse, twins written in the language that stand in for
// its adapters, situations they are set up in, and the rules every run is judged by.
#Test: {
	test: string & !=""
	args?: {...}
	seeds?: int & >0 & <=1000
	twins?: [string]: {
		// the adapter it stands in for, when no plugin gives it
		manifest?: {...}
		// where it starts; a situation may replace any top-level field
		state?: {...}
		// each verb is steps: params and $state in scope; twin.put changes state,
		// twin.record records a truth event, give is the answer
		verbs: [string]: [...]
	}
	situations?: [string]: {
		title: string
		state?: [string]: {...}
		faults?: [...{
			kind:     "offline" | "slow" | "error" | "restart" | "drift" | "corrupt" | "exhausted" | "clock"
			twin?:    string
			after?:   int & >=0 | [int & >=0, int & >=0]
			verb?:    string
			ms?:      int & >0
			message?: string
		}]
	}
	rules?: [string]: {
		title: string
		check: string
		situations?: [...string]
	}
}
