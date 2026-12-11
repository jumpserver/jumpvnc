package sshgateway

// The authenticated installation identity must match the managed account enrollment.
// Password decrypts it locally for one authenticated console submission.
type ManagedLogin struct {
	Fingerprint string
	Valid       func() bool
	Password    func() ([]byte, error)
}

const ManagedAccount = "JumpVNCUser"
