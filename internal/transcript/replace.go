package transcript

import "github.com/microsoft/agent-framework-go/message"

// ReplaceItems replaces the transcript with repaired items and writes it as
// the accepted transcript. If writing transcript.json fails, memory is left
// unchanged and the error is returned.
func (s *Store) ReplaceItems(items []*message.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	oldItems, oldSavedLen, oldEdited, oldMeta := s.Items, s.SavedLen, s.EditedPending, s.Meta
	s.Items = items
	s.SavedLen = len(items)
	s.EditedPending = false
	s.Meta.TranscriptEditPending = false
	s.rev++
	if err := s.saveTranscriptLocked(true); err != nil {
		s.Items, s.SavedLen, s.EditedPending, s.Meta = oldItems, oldSavedLen, oldEdited, oldMeta
		return err
	}
	return nil
}
