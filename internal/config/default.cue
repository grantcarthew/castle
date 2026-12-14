// Castle configuration. Restart Castle after changing it.

// Exactly two lights, in the order the window shows them.
lights: [
	{label: "Left", address: "172.30.1.53"},
	{label: "Right", address: "172.30.1.52"},
]

fan: {
	address: "172.30.1.228"
	// The UDP port Castle sends from, 1024 to 65535. Keep it the same between
	// runs: the fan holds on to a subscription for each port that contacts it.
	local_port: 25683
}
