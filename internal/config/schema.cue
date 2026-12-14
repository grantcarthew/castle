import "net"

#Config: {
	lights!: [#Light, #Light]
	fan!: {
		address!:    #Address
		local_port!: int & >=1024 & <=65535
	}
}

#Light: {
	label!:   string & !=""
	address!: #Address
}

// The last label of a host name must hold a letter, so a mistyped IP address
// such as 172.30.1.999 is not taken for one.
#Address: string & (net.IP | =~"^([A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?\\.)*([0-9][0-9-]*)?[A-Za-z]([A-Za-z0-9-]*[A-Za-z0-9])?$" | error("must be a host name or IP address, with no scheme or port"))
