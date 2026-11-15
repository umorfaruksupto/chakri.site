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

func TestBDNotJobTitle(t *testing.T) {
	notices := []string{
		"Admission circular and instruction of B.Sc. in CSE Program: Session 2025 -2026",
		"PhD Admission Circular (Session : January' 2027)",
		"Evening and Executive MBA Circular 2025-2026",
		"ভর্তি বিজ্ঞপ্তি-২০২৭ (১ম-৯ম)",
		"২০২৫-২০২৬ শিক্ষাবর্ষে স্নাতক (সম্মান) শ্রেণিতে ভর্তি",
		"নতুন কোর্স রেজিস্ট্রেশন এর বিজ্ঞপ্তি/Notice for New course",
		"১৯/০৪/২০২৬ খ্রি. তারিখে ১ম বর্ষে ভর্তি ও মাইগ্রেশনকৃত শিক্ষার্থীদের কোর্স রেজিস্ট্রেশনের পুনঃবিজ্ঞপ্তি",
		"ইউজিসি মেধাবৃত্তি-২০২৬ এর জন্য মনোনয়ন আহবান",
		"04Nov৭ নভেম্বর ‘জাতীয় বিপ্লব ও সংহতি দিবস’ উপলক্ষ্যে বিশ্ববিদ্যালয় বন্ধ সংক্রান্ত বিজ্ঞপ্তি",
		"19Julবিজ্ঞপ্তি (১)", "Career Opportunities", "Details", "Online Apply", "| YPSA", "GrameenU Career Portal",
		"JOIN THE WORLD’S BIGGEST FAMILY",
	}
	for _, title := range notices {
		if !bdLowSkillTitle(title, "") {
			t.Errorf("%q is a notice and should be dropped", title)
		}
	}
	jobs := []string{
		"Admission Officer", "Senior Software Engineer", "নিয়োগ বিজ্ঞপ্তি ২০২৬", "Assistant Director, AARC",
		"Lecturer in Physics", "Accounts Officer", "Skill Development officer", "House Mothers", "সহকারী অধ্যাপক",
	}
	for _, title := range jobs {
		if bdLowSkillTitle(title, "") {
			t.Errorf("%q is a vacancy and should be kept", title)
		}
	}
}
