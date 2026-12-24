" Syntax highlighting for ezlang (docs/design.md).
if exists("b:current_syntax")
  finish
endif

" --- Comments and text ---
syn keyword ezlangTodo TODO FIXME NOTE contained

syn match ezlangEscape "\\[nt\"\\$]" contained
syn match ezlangBadEscape "\\[^nt\"\\$]" contained
syn region ezlangInterpolation matchgroup=ezlangInterpolationDelimiter start="\${" end="}" contained contains=TOP
syn region ezlangString start=+"+ skip=+\\\\\|\\"+ end=+"+ oneline contains=ezlangEscape,ezlangBadEscape,ezlangInterpolation,@Spell

syn match ezlangNumber "\<\d\+\(\.\d\+\)\=\>"

" --- Keywords (design.md §11) ---
syn keyword ezlangConditional if else
syn keyword ezlangRepeat repeat for each in while until forever stop skip
syn keyword ezlangKeyword define output with aka
syn keyword ezlangStructure data_group make
syn keyword ezlangOperatorWord and or not
syn keyword ezlangBoolean true false
syn keyword ezlangNull null
syn keyword ezlangException attempt handle fail can_fail
syn match ezlangException "\%(\<attempt\>.*\)\@<=\<then\>"
syn keyword ezlangInclude use
syn match ezlangAttribute "^\s*@\h\w*"

" Contextual words are keywords only where the grammar uses them, so a
" variable called max or by stays a plain name elsewhere.
syn match ezlangRepeat "\%(\<repeat\>.*\)\@<=\<\%(times\|from\|down\|to\|by\)\>"
syn match ezlangKeyword "\<\%(keep\|transform\|find\|sort\)\ze\s\+each\>"
syn match ezlangKeyword "\<\%(sort\)\ze\s\+\h"
syn match ezlangKeyword "\<\%(max\|min\|sum\)\s\+of\>"
syn match ezlangKeyword "\%(\<each\>.*\)\@<=\<\%(where\|into\|by\)\>"

" --- Names ---
syn match ezlangDefined "\%(\<define\s\+\)\@<=\h\w*"
syn match ezlangType "\%(\<data_group\s\+\)\@<=\h\w*"
syn match ezlangType "\%(\<make\s\+\%(\h\w*\.\)\=\)\@<=\h\w*"

" Builtins: the prefix families (design.md §10), and the few without one.
syn match ezlangBuiltin "\<\%(cmd\|list\|dict\|stack\|queue\|math\|string\|file\|program\)_\w\+"
syn keyword ezlangBuiltin copy_of number_from enqueue dequeue help
syn keyword ezlangSpecial round

syn match ezlangOperator "->\|==\|!=\|<=\|>=\|//\|[-+*/%^<>=]"

" Comments come last: when two patterns match at the same place, the last one
" wins, and a comment's -- must not be taken for two minus signs.
syn match ezlangComment "--.*$" contains=ezlangTodo,@Spell

" --- Colors: linked to the usual groups, so every colorscheme works ---
" Comments are a muted gray, whatever the colorscheme. To change it, in your
" config: highlight ezlangComment guifg=#5c6370 (or: highlight link
" ezlangComment Comment, for the colorscheme's own comment color).
hi def ezlangComment                    ctermfg=244 guifg=#7f848e
hi def link ezlangTodo                  Todo
hi def link ezlangString                String
hi def link ezlangEscape                SpecialChar
hi def link ezlangBadEscape             Error
hi def link ezlangInterpolationDelimiter Special
hi def link ezlangNumber                Number
hi def link ezlangConditional           Conditional
hi def link ezlangRepeat                Repeat
hi def link ezlangKeyword               Keyword
hi def link ezlangStructure             Structure
hi def link ezlangOperatorWord          Operator
hi def link ezlangOperator              Operator
hi def link ezlangBoolean               Boolean
hi def link ezlangNull                  Constant
hi def link ezlangException             Exception
hi def link ezlangInclude               Include
hi def link ezlangAttribute             PreProc
hi def link ezlangDefined               Function
hi def link ezlangType                  Type
hi def link ezlangBuiltin               Function
hi def link ezlangSpecial               Special

let b:current_syntax = "ezlang"
