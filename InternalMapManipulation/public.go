package internalmapmanipulation

import domain "settlers2-final-go/DomainModel"

// NewMapData is an alias for the domain-only constructor.
func NewMapData(width, height, players int) (*MapData, error) {
	return domain.NewMapData(width, height, players)
}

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
