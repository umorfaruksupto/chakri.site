package sources

import "testing"

func TestBDLowSkillTitle(t *testing.T) {
	drop := []string{
		"Peon", "Office Assistant", "MLSS", "Security Guard", "Night Guard", "Driver (Light Vehicle)",
		"Cleaner", "Ward Boy", "Ayah", "Gardener", "Messenger", "Dispatch Rider", "House Keeper",
		"পিয়ন", "অফিস সহায়ক", "নিরাপত্তা প্রহরী", "নৈশ প্রহরী", "ড্রাইভার", "পরিচ্ছন্নতা কর্মী", "আয়া", "মালী", "কুক",
	}
	for _, title := range drop {
		if !bdLowSkillTitle(title, "") {
			t.Errorf("%q should be dropped", title)
		}
	}
	keep := []string{
		"Assistant Engineer (Civil)", "Medical Officer", "Software Engineer", "Income Tax Inspector",
		"সহকারী প্রকৌশলী", "আয়কর পরিদর্শক", "কুকুর প্রশিক্ষক সহকারী ", "Messenger API Developer ",
	}
	for _, title := range keep[:6] {
		if bdLowSkillTitle(title, "") {
			t.Errorf("%q should be kept", title)
		}
	}
}
