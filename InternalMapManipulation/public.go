package internalmapmanipulation

// Snapshot is the immutable result used by API and CLI.

func Generate(payload []byte) (Snapshot, error) {
	req, err := decodeMapRequirements(payload)
	if err != nil {
		return Snapshot{}, err
	}
	return UnifiedGenerate(req)
}

func GeneratePreview(payload []byte) ([]byte, error) {
	req, err := decodeMapRequirements(payload)
	if err != nil {
		return nil, err
	}
	s, err := unifiedGenerate(req, false)
	return s.Preview, err
}

func ValidateSWD(data []byte) error { _, err := parseSwd(data); return err }
