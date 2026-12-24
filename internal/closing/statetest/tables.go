package statetest

// The expected letter of each combination of the states around the close. No
// code of the product computes it.
//
//	q  telemetry is off in the shell of close: no warning, nothing is sent
//	s  close sends the final export
//	1  first warning: the records allow a choice; its command sends
//	m  as 1, and the command narrows the capture to metadata
//	2  second warning: a yes or a line is written first; then the command sends
//	n  as 2, and the command narrows the capture to metadata
//	3  third warning: the active choice holds the export back

// First holds the first closes: by active choice and by plan, one letter for
// each pair of the lines of factory.env and the shell. The six groups are the
// six values of the lines, and the six letters of a group the six shells.
var First = [6][6]string{
	{ // active: never stored
		"q2q22q 22222q 22222q 22n22q 22n22q qqqq2q", // plan: off
		"q2q22q s1s11q s1s11q mmsmmq 22n22q qqqq2q", // plan: yes metadata
		"q2q22q s1s11q s1s11q sss1sq 22n22q qqqq2q", // plan: yes full
		"q2q22q 22222q 22222q 22n22q s1ss1q qqqq2q", // plan: yes other
		"q2q22q 22222q 22222q 22n22q 22n22q qqqq2q", // plan: words
		"q2q22q 22222q 22222q 22n22q 22n22q qqqq2q", // plan: comment
	},
	{ // active: off
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: off
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: yes metadata
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: yes full
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: yes other
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: words
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: comment
	},
	{ // active: metadata
		"qnq3nq 2n23nq 2n23nq nnn3nq 3n33nq qqqqnq", // plan: off
		"qnq3nq s1s11q s1s11q mmsmmq 3n33nq qqqqnq", // plan: yes metadata
		"qnq3nq s1s11q s1s11q mmsmmq 3n33nq qqqqnq", // plan: yes full
		"qnq3nq 2n23nq 2n23nq nnn3nq 3n33nq qqqqnq", // plan: yes other
		"qnq3nq 2n23nq 2n23nq nnn3nq 3n33nq qqqqnq", // plan: words
		"qnq3nq 2n23nq 2n23nq nnn3nq 3n33nq qqqqnq", // plan: comment
	},
	{ // active: full
		"q2q32q 22232q 22232q 22n32q 32332q qqqq2q", // plan: off
		"q2q32q s1s11q s1s11q mmsmmq 32332q qqqq2q", // plan: yes metadata
		"q2q32q s1s11q s1s11q sss1sq 32332q qqqq2q", // plan: yes full
		"q2q32q 22232q 22232q 22n32q 32332q qqqq2q", // plan: yes other
		"q2q32q 22232q 22232q 22n32q 32332q qqqq2q", // plan: words
		"q2q32q 22232q 22232q 22n32q 32332q qqqq2q", // plan: comment
	},
	{ // active: another collector at full
		"q3q23q 33323q 33323q 33323q 23n23q qqqq3q", // plan: off
		"q3q23q 33323q 33323q 33323q 23n23q qqqq3q", // plan: yes metadata
		"q3q23q 33323q 33323q 33323q 23n23q qqqq3q", // plan: yes full
		"q3q23q 33323q 33323q 33323q s1ss1q qqqq3q", // plan: yes other
		"q3q23q 33323q 33323q 33323q 23n23q qqqq3q", // plan: words
		"q3q23q 33323q 33323q 33323q 23n23q qqqq3q", // plan: comment
	},
	{ // active: damaged
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: off
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: yes metadata
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: yes full
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: yes other
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: words
		"q3q33q 33333q 33333q 33333q 33333q qqqq3q", // plan: comment
	},
}

// Second holds the second closes, by active choice: one letter for each plan.
var Second = [6]string{
	"2ms222", // active: never stored
	"333333", // active: off
	"nmmnnn", // active: metadata
	"2ms222", // active: full
	"333333", // active: another collector at full
	"333333", // active: damaged
}
