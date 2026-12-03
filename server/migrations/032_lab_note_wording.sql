-- Lab tour wording: 不可攝影 (no photography or filming), not just 不拍照.
UPDATE signup_events SET note = replace(note, '全程不拍照', '全程不可攝影') WHERE grp = 'quantum-lab-tour';
