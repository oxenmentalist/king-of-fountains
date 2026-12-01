package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/oxenmentalist/king-of-fountains/internal/native"
)

func (s *suite) checkNavigation(snapshot string) {
	source := "Title: A Working Draft\nAuthor: A. Writer\n\n# Act One\n\nINT. WORKSHOP - MORNING #1#\n\nTools wait on a bench.\n\n## The departure\n\nEXT. STATION - DAY #2#\n\nThe train pulls away.\n\n===\n\n# Act Two\n\nINT. TRAIN - NIGHT #3#\n\nA traveler opens a notebook.\n"
	native.Follow(1, 12)
	g := s.load("navigation", source)
	s.check("outline contains sections and scenes", g["scenes"] == float64(3) && s.evaluate(`document.querySelectorAll('#outline-list .section').length===3`) == true, g["scenes"])
	s.evaluate(`KOF.command('follow-neovim');KOF.command('outline');document.querySelector('#outline-list .section button').click();document.querySelector('#outline-list .section button').focus();true`)
	s.check("collapsing a section hides its entire nested outline", s.evaluate(`document.querySelectorAll('#outline-list li[hidden]').length===3 && document.querySelector('#outline-list .section button').getAttribute('aria-expanded')==='false'`) == true, nil)
	s.load("outline-reload", "!A new opening action.\n\n"+source)
	s.check("reload preserves outline keyboard focus", s.evaluate(`document.activeElement===document.querySelector('#outline-list .section button')`) == true, nil)
	s.check("reload preserves collapsed sections across source shifts", s.evaluate(`document.querySelector('#outline-list .section button').getAttribute('aria-expanded')==='false'`) == true, nil)
	s.evaluate(`document.querySelector('#outline-list .section button').click();document.querySelectorAll('#outline-list .scene button')[2].click();true`)
	s.check("scene selection navigates to the paginated heading", s.evaluate(`(() => {const scene=[...document.querySelectorAll('#pages .scene')].find(n=>n.textContent.includes('TRAIN'));return document.querySelector('#outline-list [aria-current]').textContent.includes('TRAIN') && Math.abs(scene.getBoundingClientRect().top-document.querySelector('#reader').getBoundingClientRect().top-24)<2;})()`) == true, nil)
	s.evaluate(`document.querySelector('#outline-list .section button').click();KOF.command('follow-line',14);KOF.command('follow-neovim');true`)
	s.check("Neovim cursor reveals its active scene and section ancestors", s.evaluate(`document.querySelector('#outline-list [aria-current]').textContent.includes('STATION') && !document.querySelectorAll('#outline-list .scene')[1].hidden`) == true, nil)
	s.evaluate(`globalThis.followTop=document.querySelector('#reader').scrollTop;KOF.command('follow-line',16);true`)
	s.check("cursor movement within a scene keeps reading position", s.evaluate(`document.querySelector('#reader').scrollTop===followTop`) == true, nil)
	s.evaluate(`KOF.command('follow-neovim');KOF.command('follow-line',22);true`)
	s.check("paused follow preserves reading position", s.evaluate(`document.querySelector('#reader').scrollTop===followTop && document.querySelector('#follow-neovim').getAttribute('aria-pressed')==='false'`) == true, nil)
	s.evaluate(`KOF.command('follow-neovim');true`)
	s.check("resuming follow jumps to the latest cursor scene", s.evaluate(`document.querySelector('#outline-list [aria-current]').textContent.includes('TRAIN')`) == true, nil)
	s.revision++
	native.Begin(1, s.revision)
	s.evaluate(`true`)
	s.check("pending source revision blocks export", s.evaluate(`(() => {try {KOF.exportDocument();return false;}catch(_){return true;}})()`) == true, nil)
	native.Unchanged(1, s.revision)
	s.check("unchanged reload settles revision for export", s.evaluate(fmt.Sprintf(`KOF.exportDocument().revision===%d`, s.revision)) == true, nil)
	s.evaluate(`document.querySelector('#outline-list .section button').focus();document.activeElement.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowDown',bubbles:true}));true`)
	s.check("outline supports arrow-key navigation", s.evaluate(`document.activeElement===document.querySelector('#outline-list .scene button')`) == true, nil)
	if snapshot != "" {
		prefix := strings.TrimSuffix(snapshot, filepath.Ext(snapshot))
		for _, theme := range []string{"light", "dark"} {
			s.evaluate(`KOF.command('theme','` + theme + `');KOF.command('zoom-fit');document.querySelector('#outline-list .scene button').click();true`)
			s.capturePNG(prefix + "-outline-" + theme + ".png")
		}
		native.Resize(1, 430, 800)
		s.evaluate(`true`)
		s.capturePNG(prefix + "-outline-narrow.png")
		s.evaluate(`document.querySelector('#outline-list .scene button').click();true`)
		s.check("narrow outline closes after choosing a scene", s.evaluate(`document.querySelector('#outline').hidden`) == true, nil)
		s.capturePNG(prefix + "-outline-narrow-reading.png")
		native.Resize(1, 940, 800)
	}
	s.evaluate(`if(!KOF.inspect().outlineVisible)KOF.command('outline');KOF.command('follow-neovim');document.querySelectorAll('#outline-list .scene button')[2].focus();true`)
	s.load("outline-focused-scene-removed", "# Act One\n\nINT. FIRST - DAY\n\nA room.\n\n# Act Two\n")
	s.check("removed outline entry restores focus to a visible neighbor", s.evaluate(`document.activeElement===document.querySelectorAll('#outline-list .section button')[1] && !document.activeElement.closest('li').hidden`) == true, nil)
	s.load("outline-focused-empty", "!An action-only draft.\n")
	s.check("empty outline keeps keyboard focus on its close control", s.evaluate(`document.activeElement===document.querySelector('#outline-close')`) == true, nil)
	s.evaluate(`if(KOF.inspect().outlineVisible)KOF.command('outline');KOF.command('theme','system');true`)

	g = s.load("no-scenes", "!Only an action.\n")
	s.check("outline handles a draft without scenes", g["scenes"] == float64(0) && s.evaluate(`!document.querySelector('#outline-empty').hidden`) == true, nil)
}
