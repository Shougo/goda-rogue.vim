" goda-rogue.vim - a roguelike for Vim/Neovim on goda.vim.
"
" The Go side (the binary built from this repository) owns the whole game;
" this file sends it the actions and shows the screens it returns: lines,
" highlights, and the cursor on the player.

" The version of this Vim script that the binary goes with (ScriptVersion of
" its Go side): goda.vim refuses a binary of another one, and builds it again.
" An update builds the binary again anyway (its sources are newer:
" goda#outdated()), so it is bumped with ScriptVersion only when an older
" binary would go wrong without saying so: a request or a function of this
" script whose arguments or results changed, or a function removed. A new
" method needs no bump: an older binary says "unknown method".
let s:version = #{version: 9, module: 'github.com/Shougo/goda-rogue.vim'}

" The repository: the Go module of the binary.
let s:root = expand('<sfile>:p:h:h', 1)

let s:ns = has('nvim') ? nvim_create_namespace('goda-rogue') : 0

" Highlights over the others, by their level: the background of the tile the
" player faces, and over it that of an enemy that could kill the player.  The
" light in the dark is under all of them, the flashes of blows over them.
let s:over = #{GodaRogueFacing: 1, GodaRogueFacingFar: 1, GodaRogueLethal: 2,
      \ GodaRogueLamp: -1, GodaRogueLampDim: -1,
      \ GodaRogueHurt1: 3, GodaRogueHurt2: 3, GodaRogueHurt3: 3,
      \ GodaRogueHurt4: 3, GodaRogueCrit1: 3, GodaRogueCrit2: 3,
      \ GodaRogueCrit3: 3, GodaRogueCrit4: 3}

" The windows beside the game (a popup in Vim, a floating window in Neovim):
" the mini-map ("map") and the items carried ("items"), by name, and their
" buffers in Neovim.
let s:floats = {}
let s:float_bufs = {}

" ---------------------------------------------------------------------------
" Setup

" The options (goda_rogue#set_option()), and what they are if not set. (Not
" g:goda_rogue#binary and g:goda_rogue#config_dir, which goda.vim reads.)
let s:options = {}
let s:defaults = #{
      \ alert_wait: 300,
      \ braille: v:true,
      \ data_dir: '',
      \ debug: v:false,
      \ effects: v:true,
      \ kept_bot_replays: 10,
      \ kept_replays: 50,
      \ language: '',
      \ prompt_func: '',
      \ replay_interval: 300,
      \ }

" Set the options of the |Dictionary| {key}, or the option {key} to {value}.
" Those of a run being played show at once.
function! goda_rogue#set_option(key, value = v:null) abort
  let options = type(a:key) == v:t_dict ? a:key : {a:key: a:value}
  for name in keys(options)
    if !has_key(s:defaults, name)
      call s:print_error('set_option: no such option: ' . name)
      return
    endif
  endfor
  call extend(s:options, options)
  if s:game_winid() != 0 && goda#is_running('rogue')
    call s:setup()
    call s:redraw_all()
  endif
endfunction

" The option {name}: that set, else the variable g:goda_rogue#{name}, else
" the default.
function! s:option(name) abort
  return get(s:options, a:name,
        \ get(g:, 'goda_rogue#' . a:name, s:defaults[a:name]))
endfunction

" Tell the plugin what only the editor knows: the options, and the data
" directory of Neovim.  The plugin makes the paths of the data directory:
" the replays, the records, the user's dungeons...
function! s:setup() abort
  let data_dir = s:option('data_dir')
  call goda#request('rogue', 'setup', #{
        \ data_dir: empty(data_dir) ? '' : expand(data_dir, 1),
        \ nvim_data: has('nvim') ? stdpath('data') : '',
        \ language: s:option('language'),
        \ no_braille: s:option('braille') ? v:false : v:true,
        \ no_effects: s:option('effects') ? v:false : v:true,
        \ no_blocks: strdisplaywidth('▀') == 1 ? v:false : v:true})
endfunction

" goda#request() of the plugin for {method}, after s:setup().
function! s:request(method, ...) abort
  call s:setup()
  return call('goda#request', ['rogue', a:method] + a:000)
endfunction

" {text} (Japanese) in the language of the messages (the option language),
" as the plugin translates it.  (cmd/i18n finds the texts given to it.)
function! s:tr(text) abort
  try
    return s:request('tr', a:text)
  catch
    return a:text
  endtry
endfunction

" The paths of the data directory (where the runs are kept: the replay of
" the last run, also the suspended run, the replays saved by
" goda_rogue#save_replay(), those of the runs before, the memos).
function! s:paths() abort
  return s:request('paths')
endfunction

" The replay file of the last run.
function! goda_rogue#last_replay() abort
  return s:paths().last_replay
endfunction

" The replay file of the last run a bot played (goda_rogue#watch_bot()).
function! goda_rogue#bot_replay() abort
  return s:paths().bot_replay
endfunction

" The binary is built from this repository by goda.vim, into the cache
" directory, when there is none, its sources are newer (an update, or the
" dungeons changed), or it is of another version; with
" g:goda_rogue#binary the user builds it, and g:goda_rogue#config_dir is a
" copy of the repository to build instead (other dungeons, say). The binary
" has no "status" to ask: it has no configuration that can be invalid.
let s:goda = goda#configured#new('rogue',
      \ extend(#{dir: s:root, status: v:false}, s:version))

" Deprecated: goda#rebuild('rogue') (goda.vim 0.19.0 or later) builds it.
function! goda_rogue#build() abort
  if exists('*goda#rebuild')
    call goda#rebuild('rogue')
  else
    call s:goda.build()
    call s:goda.register()
  endif
endfunction

call s:goda.register()

" ---------------------------------------------------------------------------
" Highlights: the groups of the Go side, whose colors it gives too
" (highlight.go), by 'background'.  Defined when a game is first shown,
" and again when the colors change.

let s:highlighted = v:false

function! s:highlights() abort
  try
    let cmds = s:request('highlights', &background)
  catch
    call s:print_error(v:exception)
    return
  endtry
  for cmd in cmds
    execute cmd
  endfor
  let s:highlighted = v:true
  " (The pictures shown do not draw what does not move again.)
  let groups = s:title_defined
  let s:title_defined = {}
  call s:title_groups(groups)
endfunction

augroup goda-rogue
  autocmd!
  autocmd ColorScheme * if s:highlighted | call s:highlights() | endif
  autocmd OptionSet background if s:highlighted | call s:highlights() | endif
  autocmd VimResized,WinResized * call s:redraw_all()
  " Shown again (CTRL-^).
  autocmd BufWinEnter goda-rogue://zukan call s:zukan_start()
augroup END

" ---------------------------------------------------------------------------
" API

" The dungeons there are: [{id, name, description, floors}].
function! goda_rogue#dungeons() abort
  return s:request('dungeons')
endfunction

" The version of goda-rogue.vim (of its binary), as "0.3.0" ("0.3.0+" after it).
function! goda_rogue#version() abort
  return goda#request('rogue', 'version')
endfunction

" The seed of the run (played, over or watched) to share: with the dungeon,
" the version and a check of its floors, which another game is to make the
" same.  It is shown too.  '' with no run, or for a problem.
function! goda_rogue#share_seed() abort
  try
    let seed = s:request('share_seed')
  catch
    call s:print_error(v:exception)
    return ''
  endtry
  if seed ==# ''
    call s:print_error(s:tr('共有するシードがない。'))
  else
    echomsg seed
  endif
  return seed
endfunction

" Start a new game in the current window. {options}:
"   dungeon	The ID of the dungeon (goda_rogue#dungeons()).  Default: ask
"		which one, with the selection UI.
"   seed	The same seed makes the same floors (a string or a number), or
"		one shared (goda_rogue#share_seed()): refused if this game
"		makes other floors of it.
"		Default: a random one.
"   debug	Enables the debug mode.  Default: the option debug.
"   challenge	The ID of a challenge (縛り) of the dungeon
"		(goda_rogue#dungeons() "challenges").  Default: none.
"   challenge_number
"		The number the challenge asks (? in its rules).
"   problem	The ID of a problem to solve (goda_rogue#problems()).
" A suspended run is offered to be resumed first.
function! goda_rogue#start(options = {}) abort
  let options = copy(a:options)
  if type(get(options, 'seed', '')) == v:t_number
    let options.seed = string(options.seed)
  endif
  call s:show_title()
  call s:menu('start', options)
endfunction

" Show the title screen in the current window, under the menus: the
" buffer it replaces comes back if the menus are left (s:menu_do).  It
" moves from {step} on: s:title_intro leaves out its start.
function! s:show_title(step = 0) abort
  if !s:highlighted
    call s:highlights()
  endif
  let bufnr = s:scratch('title')
  if bufnr('%') != bufnr
    let s:before_title = bufnr('%')
  endif
  execute 'buffer' bufnr
  setlocal nowrap nolist nonumber norelativenumber nospell
  setlocal nocursorline nocursorcolumn signcolumn=no foldcolumn=0 colorcolumn=
  " (No undo of its steps.)
  setlocal undolevels=-1
  let s:title_step = s:option('effects') ? a:step : -1
  let s:title_skip = v:false
  call s:draw_title()
  call timer_stop(s:title_timer)
  if s:title_step >= 0
    let s:title_timer = timer_start(s:title_wait, {-> s:title_tick()}, #{repeat: -1})
  endif
endfunction

" The title screen moves (titleanim.go): the step shown, from 0 (-1 for the
" one that does not move, without the option effects), the timer of the
" steps and the time between them (ms).
let s:title_step = -1
let s:title_timer = -1
let s:title_wait = 80

" The steps of the start of it (titleIntro), and whether to skip the rest of
" them: a menu is answered.
let s:title_intro = 34
let s:title_skip = v:false

" Show the next step of the title screen, while the menus over it wait: what
" it changes only.  Its window need not be the current one.
function! s:title_tick() abort
  let bufnr = bufnr('goda-rogue://title')
  if bufnr < 0 || empty(win_findbuf(bufnr))
    call s:title_stop()
    return
  endif
  " In another tab page, or under a message to be read: later.
  if bufwinid(bufnr) < 0 || mode() ==# 'r'
    return
  endif
  let next = max([s:title_step + 1, s:title_skip ? s:title_intro : 0])
  try
    let change = s:request('title_step', getbufvar(bufnr, 'goda_rogue_title_size'),
          \ s:title_step, next)
    call s:title_groups(change.highlights)
  catch
    call s:title_stop()
    return
  endtry
  let s:title_step = next
  call s:apply_change(bufnr, change)
  redraw
endfunction

" Show what {change} changes ({lines: [{line, text}], highlights}) in the
" buffer {bufnr}.
function! s:apply_change(bufnr, change) abort
  call setbufvar(a:bufnr, '&modifiable', 1)
  for line in a:change.lines
    if getbufline(a:bufnr, line.line) !=# [line.text]
      call setbufline(a:bufnr, line.line, line.text)
    endif
    call s:clear_highlights(a:bufnr, line.line)
  endfor
  call setbufvar(a:bufnr, '&modifiable', 0)
  call s:add_highlights(a:bufnr, a:change.highlights)
endfunction

function! s:title_stop() abort
  call timer_stop(s:title_timer)
  let s:title_timer = -1
endfunction

" The groups defined since the last s:highlights() (a color scheme clears
" them, though hlexists() still finds them).
let s:title_defined = {}

" Define the groups of the color pictures in {highlights} that are not yet:
" the monsters have many, and what moves has pairs of colors that no still
" picture has.
function! s:title_groups(highlights) abort
  let new = filter(keys(a:highlights),
        \ {_, group -> group =~# '^GodaRogueBlock' && !has_key(s:title_defined, group)})
  if !empty(new)
    for group in new
      let s:title_defined[group] = 1
    endfor
    for cmd in s:request('title_highlights', new)
      execute cmd
    endfor
  endif
endfunction

" Draw the title screen in the current window, for its size: again when
" the size changed (s:redraw_all, s:prompt_row).
function! s:draw_title() abort
  let size = s:size()
  try
    let screen = s:request('title', size, s:title_step)
  catch
    call s:print_error(v:exception)
    return
  endtry
  let b:goda_rogue_title_size = size
  setlocal modifiable
  silent %delete _
  call setline(1, screen.lines)
  setlocal nomodifiable
  call s:highlight_buffer(bufnr('%'), screen.highlights)
  call cursor(screen.cursor[0], screen.cursor[1])
endfunction

function! goda_rogue#_draw_title() abort
  call s:draw_title()
endfunction

" The screen row (from 1) where a window of the menus {h} rows high (and
" its borders) opens: under the title screen, if it is the current window
" and there is room (Shougo 2026-12-06: it covered the title), else 0 (the
" middle).  The title screen is drawn again first if the window changed
" size meanwhile (resized while a question waited).
function! s:prompt_row(h) abort
  if bufname('%') !=# 'goda-rogue://title'
    return 0
  endif
  if get(b:, 'goda_rogue_title_size', {}) != s:size()
    call s:draw_title()
  endif
  let last = prevnonblank(line('$'))
  let pos = screenpos(win_getid(), last, 1)
  if pos.row == 0
    return 0
  endif
  " A blank line, then the window.
  let row = pos.row + 2
  return row + a:h + 1 <= &lines - &cmdheight ? row : 0
endfunction

" Leave the title screen for the buffer it replaced, if it is shown.
function! s:leave_title() abort
  if bufname('%') ==# 'goda-rogue://title' && bufexists(get(s:, 'before_title', -1))
    execute 'buffer' s:before_title
  endif
endfunction

" ---------------------------------------------------------------------------
" Menus: those before a run are the plugin's (menu.go).  Each step shows a
" prompt, whose answer goes back (menu_answer), or calls for what to do:
" start a run, resume it, watch a bot...

" Start the menus of {mode} ("start" or "continue") with {options}.
function! s:menu(mode, options) abort
  try
    let reply = s:request('menu', #{mode: a:mode, options: a:options})
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:menu_do(reply)
endfunction

" Answer the prompt of the menus with {answer}: a choice from 1 (0 or less
" for none), a text (v:null when cancelled), or v:true.
function! s:menu_answer(answer) abort
  let s:title_skip = v:true
  try
    let reply = s:request('menu_answer', a:answer)
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:menu_do(reply)
endfunction

" Do what {reply} of the menus says.
function! s:menu_do(reply) abort
  let reply = a:reply
  if get(reply, 'message', '') !=# ''
    echomsg '[goda-rogue] ' . reply.message
    let s:menu_note = has_key(reply, 'prompt') ? '[goda-rogue] ' . reply.message : ''
  endif
  let call = get(reply, 'call', '')
  if call ==# 'start'
    call s:start_game(reply.options)
  elseif call ==# 'resume'
    call s:resume()
  elseif call ==# 'continue'
    call s:continue(extend(#{keep: s:option('kept_replays')}, reply.options))
  elseif call ==# 'watch_bot'
    call goda_rogue#watch_bot(reply.options)
  elseif call ==# 'zukan'
    call s:leave_title()
    call s:zukan(v:true)
  elseif call ==# 'save_replay'
    if !empty(goda_rogue#save_replay())
      call s:menu_answer(v:true)
    endif
  elseif has_key(reply, 'prompt')
    call s:menu_ask(reply.prompt)
  else
    " The menus left: back from the title screen.
    call s:leave_title()
  endif
endfunction

function! s:menu_ask(prompt) abort
  if get(a:prompt, 'input', v:false)
    " (A path as the user writes it: "~", relative to the current directory.)
    let file = get(a:prompt, 'file', v:false)
    call s:ask_text(a:prompt, {text -> s:menu_answer(
          \ file && !empty(text) ? fnamemodify(expand(text, 1), ':p') : text)})
    return
  endif
  call s:select(a:prompt.title, a:prompt.choices, {idx -> s:menu_answer(idx)},
        \ get(a:prompt, 'cancel', ''))
endfunction

function! goda_rogue#problems() abort
  return s:request('problems')
endfunction

" Start the problem played now again, from its start (what was played of
" it is not kept as solved or failed).
function! goda_rogue#retry() abort
  try
    let id = goda#request('rogue', 'problem')
  catch
    call s:print_error(v:exception)
    return
  endtry
  if id ==# ''
    call s:print_error(s:tr('問題を解いていない。'))
    return
  endif
  call s:start_game(#{problem: id})
endfunction

" The buffer "goda-rogue://{name}", made a scratch one (not a file, not
" listed, kept when hidden): its number.
function! s:scratch(name) abort
  let bufnr = bufadd('goda-rogue://' . a:name)
  call setbufvar(bufnr, '&buftype', 'nofile')
  call setbufvar(bufnr, '&bufhidden', 'hide')
  call setbufvar(bufnr, '&swapfile', 0)
  call setbufvar(bufnr, '&buflisted', 0)
  call bufload(bufnr)
  return bufnr
endfunction

" Show {lines} in the scratch buffer {name} (s:scratch()), read-only, in
" the current window, with the 'filetype' {filetype} if not empty.
function! s:show_lines(name, lines, filetype) abort
  execute 'buffer' s:scratch(a:name)
  setlocal modifiable
  silent %delete _
  call setline(1, a:lines)
  setlocal nomodifiable nowrap
  if !empty(a:filetype)
    let &l:filetype = a:filetype
  endif
endfunction

" Show the game buffer in the current window.
function! s:open_buffer() abort
  if !s:highlighted
    call s:highlights()
  endif
  execute 'buffer' s:scratch('game')
  setlocal nowrap nolist nonumber norelativenumber nospell
  setlocal nocursorline nocursorcolumn signcolumn=no foldcolumn=0 colorcolumn=
  setlocal nomodifiable
  setlocal filetype=goda-rogue

  " The mini-map goes with the game buffer.
  autocmd! goda-rogue * <buffer>
  autocmd goda-rogue BufLeave <buffer> call s:close_floats()
  autocmd goda-rogue BufEnter <buffer> call goda_rogue#do('redraw')
endfunction

function! s:start_game(options) abort
  call s:open_buffer()
  let options = extend(copy(a:options),
        \ #{keep: s:option('kept_replays')})
  " (A boolean for the Go side, whatever was given: 1, v:true, ...)
  let options.debug = get(options, 'debug', s:option('debug'))
        \ ? v:true : v:false
  try
    let screen = s:request('start', options, s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  " A new run: the memo of the last one goes.
  call delete(s:memo_path('run'))
  call s:draw(screen)
  call s:hint_mappings()
endfunction

" There are no default mappings: with none of the game mapped in its
" buffer (a first run), tell where the examples are.
function! s:hint_mappings() abort
  if empty(filter(maplist(), {_, m -> m.buffer && get(m, 'rhs', '') =~# 'goda_rogue#'}))
    echomsg '[goda-rogue] '
          \ . s:tr('キーが割り当てられていません。:help goda-rogue-examples を見てください。')
  endif
endfunction

function! s:resume() abort
  call s:open_buffer()
  try
    let screen = s:request('resume', '', s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:draw(screen)
  call s:hint_mappings()
endfunction

" Open the memo {which} in a window under the game: "run" (the default),
" of the run, kept while it is suspended and gone when a new run starts,
" or "all", kept for every run.  It is written when its window is left.
function! goda_rogue#memo(which = 'run') abort
  if a:which !=# 'run' && a:which !=# 'all'
    call s:print_error('goda_rogue#memo(): "run" or "all": ' . a:which)
    return
  endif
  let path = s:memo_path(a:which)
  call mkdir(fnamemodify(path, ':h'), 'p')
  execute 'botright 10split' fnameescape(path)
  setlocal bufhidden=wipe noswapfile
  autocmd! goda-rogue * <buffer>
  autocmd goda-rogue BufLeave,WinLeave <buffer> silent! update
endfunction

function! s:memo_path(which) abort
  return s:paths()[a:which ==# 'all' ? 'memo' : 'run_memo']
endfunction

" Suspend the run: it is kept in its replay file, and goda_rogue#start()
" offers to resume it.  The same as goda_rogue#do('suspend').
function! goda_rogue#suspend() abort
  if &filetype !=# 'goda-rogue'
    return
  endif
  " (The Go side takes the run back from a bot playing it.)
  try
    call goda#request('rogue', 'do', 'suspend', [], s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:close_prompt()
  call s:close_floats()
  setlocal modifiable
  silent %delete _
  call setline(1, ['', '  ' . s:tr('冒険を中断した。'), '',
        \ '  ' . s:tr('goda_rogue#start() で再開できる。')])
  setlocal nomodifiable
endfunction

" Save the replay of the last run as {name} (default: the date and time)
" in the directory of the replays, and return its path ('' if it could not
" be saved).  {file} is the replay to save instead of that of the last run:
" goda_rogue#bot_replay(), say.
function! goda_rogue#save_replay(name = '', file = '') abort
  try
    let dst = s:request('save_replay', expand(a:file, 1), a:name)
  catch
    call s:print_error(v:exception)
    return ''
  endtry
  echomsg '[goda-rogue] the replay is saved: ' . dst
  return dst
endfunction

" State files (|goda-rogue-states|): a scene of the debug mode, as text, in
" the data directory.

" Start a run in the debug mode from the state file {name} (a path, or a
" name in the state directory; asked, with completion, if empty).
function! goda_rogue#load_state(name = '') abort
  let name = a:name
  try
    if empty(name)
      let s:complete = s:request('states')
      let name = input(s:tr('状態ファイル') . ': ', '', 'customlist,goda_rogue#_complete_text')
      call s:clear_cmdline()
      if empty(name)
        return
      endif
    endif
    let text = s:request('read_state', expand(name, 1))
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:start_game(#{state: text})
endfunction

" Write the scene of the run as the state file {name} in the state
" directory (default: the date and time), and return its path.
function! goda_rogue#dump_state(name = '') abort
  try
    let path = s:request('dump_state', a:name)
  catch
    call s:print_error(v:exception)
    return ''
  endtry
  echomsg '[goda-rogue] the state is saved: ' . path
  return path
endfunction

" Show the records of the finished runs (番付) in the buffer
" "goda-rogue://records": the best run of each dungeon, then every run.
function! goda_rogue#records() abort
  try
    let lines = s:request('records')
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:show_lines('records', lines, 'goda-rogue-records')
endfunction

" Show the book of the monsters (モンスター図鑑) in the buffer
" "goda-rogue://zukan": the pictures of every family and what its ranks do;
" in a run, with the numbers and the floors of its dungeon.
function! goda_rogue#zukan() abort
  call s:zukan(v:false)
endfunction

" Leave the book for the buffer it replaced, and for the menus over the title
" screen if it was opened from them.
function! s:leave_zukan() abort
  let from_menu = s:zukan_from_menu
  let s:zukan_from_menu = v:false
  if bufexists(s:before_zukan)
    execute 'buffer' s:before_zukan
  else
    enew
  endif
  if from_menu
    call s:show_title(s:title_intro)
    call s:menu_answer(v:true)
  endif
endfunction

" Whether the book was opened from the menus.
let s:zukan_from_menu = v:false

" {bare}: not of the run (from the menus).
function! s:zukan(bare) abort
  if !s:highlighted
    call s:highlights()
  endif
  try
    let page = s:request('zukan', s:size().width, a:bare)
  catch
    call s:print_error(v:exception)
    return
  endtry
  if bufname('%') !=# 'goda-rogue://zukan'
    let s:before_zukan = bufnr('%')
    let s:zukan_from_menu = a:bare
  endif
  execute 'buffer' s:scratch('zukan')
  " The way back (Shougo 2026-12-30), before the 'filetype': the user's
  " mappings win.
  nnoremap <buffer><silent><nowait> <Esc> <Cmd>call <SID>leave_zukan()<CR>
  nnoremap <buffer><silent><nowait> q <Cmd>call <SID>leave_zukan()<CR>
  call s:show_lines('zukan', page.lines, 'goda-rogue-zukan')
  call s:highlight_buffer(bufnr('%'), page.highlights)
  setlocal undolevels=-1
  call cursor(1, 1)
  call s:zukan_start()
endfunction

" The pictures of the book move (pictureanim.go), those in sight only: the
" timer, the step, the lines shown at it, and the time between the steps
" (ms), also of the picture of a prompt.
let s:zukan_timer = -1
let s:zukan_shown = #{step: -1, lines: []}
let s:picture_wait = 100

function! s:zukan_start() abort
  call timer_stop(s:zukan_timer)
  let s:zukan_shown = #{step: -1, lines: []}
  if s:option('effects')
    let s:zukan_timer = timer_start(s:picture_wait, {-> s:zukan_tick()}, #{repeat: -1})
  endif
endfunction

function! s:zukan_tick() abort
  let bufnr = bufnr('goda-rogue://zukan')
  if bufnr < 0 || empty(win_findbuf(bufnr))
    call timer_stop(s:zukan_timer)
    return
  endif
  " Not while something is typed on the command line or selected.
  let winid = bufwinid(bufnr)
  if winid < 0 || mode(1) !=# 'n'
    return
  endif
  let lines = [line('w0', winid), line('w$', winid)]
  let from = lines == s:zukan_shown.lines ? s:zukan_shown.step : -1
  let step = s:zukan_shown.step + 1
  try
    let change = s:request('zukan_step', lines[0], lines[1], from, step)
  catch
    call timer_stop(s:zukan_timer)
    return
  endtry
  let s:zukan_shown = #{step: step, lines: lines}
  if !empty(change.lines)
    call s:apply_change(bufnr, change)
    redraw
  endif
endfunction

" Compare the replay {file} (default: the last run) with a bot of {style}
" (default: "careful"), in the buffer "goda-rogue://compare": the decisions
" where the bot would have done another kind of thing than the player (a
" step in another direction is the same kind), how often each, and each
" one with the state it was taken in.
function! goda_rogue#compare_bot(file = '', style = '') abort
  try
    let lines = s:request('compare', expand(a:file, 1), a:style)
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:show_lines('compare', lines, '')
endfunction

" Watch the replay {file} (default: the last run) in the current window: it
" plays by itself, an action every replay_interval (the option)
" milliseconds; goda_rogue#replay_pause() pauses it or plays it again, and
" goda_rogue#replay_step() steps it an action.
function! goda_rogue#replay(file = '') abort
  let file = empty(a:file) ? '' : fnamemodify(expand(a:file, 1), ':p')
  call s:open_buffer()
  try
    let screen = s:request('watch', file, s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:draw(screen)
  call s:play()
endfunction

" Play on from the run of the replay {file} (another player's, say): from
" its end, or from the turn {turn} (the last action done by then), in the
" current window.  The run is the player's from there, marked [続き] in the
" records; its replay starts with the actions of {file}.
function! goda_rogue#continue(file, turn = 0) abort
  call s:menu('continue', #{from: fnamemodify(expand(a:file, 1), ':p'), turn: a:turn,
        \ keep: s:option('kept_replays')})
endfunction

function! s:continue(options) abort
  call s:open_buffer()
  try
    let screen = s:request('continue', a:options, s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call delete(s:memo_path('run'))
  call s:draw(screen)
  call s:hint_mappings()
endfunction

" Hand the run being played over to a bot of the style {style}
" ("careful", the default, "reckless" or "farming"), which plays it on an action
" every replay_interval (the option) milliseconds; again (or any key of the
" game), take it back.  The replay marks where, and the records show the
" run as [Bot].
function! goda_rogue#bot_play(style = 'careful') abort
  if &filetype !=# 'goda-rogue'
    return
  endif
  try
    let screen = goda#request('rogue', 'bot_play', a:style,
          \ s:option('replay_interval'), s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:draw(screen)
  if get(screen, 'notice', '') !=# ''
    redraw
    echo '[goda-rogue] ' . screen.notice
  endif
endfunction

" Watch a bot play a new run in the current window, as a replay is watched:
" it plays by itself, an action every replay_interval (the option)
" milliseconds; goda_rogue#replay_pause() and goda_rogue#replay_step() pause
" and step it.  The run is the bot's: it has no record, its replay goes to
" goda_rogue#bot_replay() (those of the runs before are kept beside it, in
" "bot"), and a suspended run is left as it is.  {options}:
"   dungeon	The ID of the dungeon.  Default: "cave".
"   seed	As in goda_rogue#start().
"   style	How the bot plays: "careful" (the default), "reckless" or
"		"farming".
function! goda_rogue#watch_bot(options = {}) abort
  let options = {}
  for key in ['dungeon', 'course', 'seed', 'style']
    if has_key(a:options, key)
      let options[key] = type(a:options[key]) == v:t_number
            \ ? string(a:options[key]) : a:options[key]
    endif
  endfor
  let options.keep = s:option('kept_bot_replays')
  call s:open_buffer()
  try
    let screen = s:request('bot', options, s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:draw(screen)
  call s:play()
endfunction

" ---------------------------------------------------------------------------
" The clock: what plays by itself (a replay, a bot watched, a bot playing
" the run) is played by the Go side (clock.go), an action every
" replay_interval (the option) milliseconds; it sends the screens to
" goda_rogue#_draw().

" Play what is watched in the game buffer, by itself, until the buffer is
" left.
function! s:play() abort
  autocmd goda-rogue BufLeave <buffer> call s:halt()
  try
    call s:request('play', s:option('replay_interval'))
  catch
    call s:print_error(v:exception)
  endtry
endfunction

" Stop the clock (a bot playing the run gives it back).
function! s:halt() abort
  try
    call goda#request('rogue', 'halt')
  catch
    call s:print_error(v:exception)
  endtry
endfunction

" The window of the game buffer (0 if none).
function! s:game_winid() abort
  let winids = win_findbuf(bufnr('goda-rogue://game'))
  return empty(winids) ? 0 : winids[0]
endfunction

" The serial of the last screen drawn of what plays by itself.
let s:serial = 0

" Draw {screen}, sent by the clock, in the game window: not if a newer
" one is drawn already; with none, the clock stops.
function! goda_rogue#_draw(screen) abort
  let winid = s:game_winid()
  if winid == 0
    call goda#notify('rogue', 'halt')
    return
  endif
  if get(a:screen, 'serial', 0) <= s:serial
    return
  endif
  let s:clock_screen = a:screen
  call win_execute(winid, 'call s:draw(s:clock_screen)')
  if !has('nvim')
    " Vim does not redraw after what a channel calls: the screen stood
    " still until the next key.
    redraw
  endif
endfunction

" Pause the replay or the bot being watched, or play it again.
function! goda_rogue#replay_pause() abort
  try
    call goda#request('rogue', 'pause')
  catch
    call s:print_error(v:exception)
  endtry
endfunction

" Step the replay or the bot being watched {n} actions (-1: to its end).
function! goda_rogue#replay_step(n = 1) abort
  let winid = s:game_winid()
  if winid == 0
    return
  endif
  call win_execute(winid, 'call s:step(' . a:n . ')')
endfunction

function! s:step(n) abort
  try
    let r = goda#request('rogue', 'step', a:n, s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:draw(r.screen)
endfunction

" Play what plays by itself (a replay, a bot watched, a bot playing the run)
" at another speed: an action every {speed} milliseconds, or {speed} times as
" fast ("*2") or as slow ("/2") as now.  It sets the option
" replay_interval, so that the next ones play so too, and returns it.
function! goda_rogue#replay_speed(speed) abort
  let interval = s:option('replay_interval')
  if type(a:speed) == v:t_number
    let interval = a:speed
  else
    let m = type(a:speed) != v:t_string ? [] : matchlist(a:speed,
          \ '^\([*/]\)\(\d\+\%(\.\d\+\)\?\)$')
    let times = empty(m) ? 0.0 : str2float(m[2])
    if times <= 0.0
      call s:print_error('replay_speed: not milliseconds, "*2" nor "/2": ' . string(a:speed))
      return interval
    endif
    let interval = float2nr(round(m[1] ==# '*' ? interval / times : interval * times))
  endif
  let interval = max([interval, 1])
  let s:options.replay_interval = interval
  if s:game_winid() != 0
    try
      call goda#request('rogue', 'interval', interval)
    catch
      call s:print_error(v:exception)
      return interval
    endtry
  endif
  redraw
  echo printf('[goda-rogue] an action every %d ms', interval)
  return interval
endfunction

" Run the action {action} of the game, with its arguments: >
"	call goda_rogue#do('move', 'left')
" Actions: move, dash, rush and turn (with a direction: left, right, up,
" down, upleft, upright, downleft, downright), attack, shoot, wait, stairs,
" pickup, inventory, foot, choose (an index, from 0), cancel, look, map,
" items, log, redraw, suspend, debug.
function! goda_rogue#do(action, ...) abort
  if &filetype !=# 'goda-rogue'
    return
  endif
  " (Any key of the game takes the run back from a bot playing it, and
  " stops its clock: the Go side.)
  if a:action ==# 'suspend'
    call goda_rogue#suspend()
    return
  endif
  try
    let screen = goda#request('rogue', 'do', a:action, a:000, s:size())
  catch /no game/
    " A key of the game buffer with no run (suspended, or one that could
    " not be resumed): no error, a hint (Muse's play: the error of the
    " plugin showed as it was).
    echomsg '[goda-rogue] ' . s:tr('冒険をしていない。goda_rogue#start() で始めるか、再開できる。')
    return
  catch
    call s:print_error(v:exception)
    return
  endtry
  call s:draw(screen)
  if get(screen, 'alert', v:false)
    call s:alert()
  endif
  " The run is over, and the player chose what comes next.
  let next = get(screen, 'next', '')
  if next ==# 'retry' && has_key(screen, 'problem')
    call s:start_game(#{problem: screen.problem})
  elseif next ==# 'retry'
    let options = #{dungeon: screen.dungeon}
    for key in ['course', 'seed', 'challenge', 'challenge_number']
      if has_key(screen, key)
        let options[key] = screen[key]
      endif
    endfor
    call goda_rogue#start(options)
  elseif next ==# 'dungeons'
    call goda_rogue#start()
  elseif next ==# 'floor'
    call goda_rogue#retry_floor(screen.bot)
  endif
endfunction

" Play again the floor the run over was lost on, or that of the replay
" being watched, from the arrival there, or {before} turns before its end
" (the turn watched): by a bot ({who} "careful", the default, "reckless" or
" "farming"), which plays it by itself as goda_rogue#bot_play() does, or
" by the player ("human").  No handing over; through the floor, the run is
" over.  Its replay goes on from that of the run.
function! goda_rogue#retry_floor(who = 'careful', before = 0) abort
  if &filetype !=# 'goda-rogue'
    return
  endif
  try
    let screen = s:request('retry_floor', #{bot: a:who, before: a:before,
          \ interval: s:option('replay_interval'),
          \ keep: s:option('kept_replays')}, s:size())
  catch
    call s:print_error(v:exception)
    return
  endtry
  call delete(s:memo_path('run'))
  call s:draw(screen)
endfunction

" An enemy came into sight: drop the keys typed ahead (a held key), and
" stop for alert_wait (the option) milliseconds, dropping those typed
" meanwhile too.
function! s:alert() abort
  let wait = s:option('alert_wait')
  if wait < 0
    return
  endif
  redraw
  while getchar(0) isnot# 0
  endwhile
  if wait > 0
    execute 'sleep' wait . 'm'
    while getchar(0) isnot# 0
    endwhile
  endif
endfunction

" ---------------------------------------------------------------------------
" Drawing

" The size of the text area of the current window.
function! s:size() abort
  let info = getwininfo(win_getid())[0]
  return #{width: winwidth(0) - info.textoff, height: winheight(0)}
endfunction

" How long a frame of what flies or burns is shown, in milliseconds.
let s:frame_wait = 30

" Show the frames of {screen}, one after the other, before the screen: the
" traces of the arrows, the bolts, the fire of the action, and who rushes or
" is blown away on its way (the player too: the cursor goes along).  A key typed
" meanwhile skips the rest.
function! s:play_frames(screen) abort
  for frame in get(a:screen, 'frames', [])
    if getchar(1) isnot# 0
      return
    endif
    call s:set_lines(frame.lines)
    call s:highlight_buffer(bufnr('%'), frame.highlights)
    if has_key(frame, 'cursor')
      call cursor(frame.cursor[0], frame.cursor[1])
    endif
    redraw
    execute 'sleep' s:frame_wait . 'm'
  endfor
endfunction

" Set {lines} as those of the current buffer (the game's).
function! s:set_lines(lines) abort
  setlocal modifiable
  call setline(1, a:lines)
  if line('$') > len(a:lines)
    silent call deletebufline('%', len(a:lines) + 1, '$')
  endif
  setlocal nomodifiable
endfunction

" Show {screen} of the Go side in the current buffer.
function! s:draw(screen) abort
  let s:serial = max([s:serial, get(a:screen, 'serial', 0)])
  call s:play_frames(a:screen)
  call s:set_lines(a:screen.lines)

  let s:under_map = get(a:screen, 'under', 4)
  let s:picture_end = get(a:screen, 'picture_end', 0)
  call s:highlight_buffer(bufnr('%'), a:screen.highlights)
  " The map fits in the window: no horizontal scroll for the cursor near
  " its edge (the user's 'sidescrolloff', which a :set also gives this
  " window), and the lines from their start (the status line is longer
  " than the window).
  if &l:sidescrolloff != 0
    setlocal sidescrolloff=0
  endif
  call s:result_start(get(a:screen, 'picture_moves', v:false))
  call cursor(a:screen.cursor[0], a:screen.cursor[1])
  " From its first line too: the screen is made for the window's height,
  " and a window made smaller (the log under it) and back kept it
  " scrolled, the status line out of sight (Muse's play).
  let view = winsaveview()
  if view.leftcol != 0 || view.topline != 1
    call winrestview(#{leftcol: 0, topline: 1})
  endif

  call s:draw_floats(a:screen)
  call s:close_picture()

  if has_key(a:screen, 'log')
    call s:show_log(a:screen.log)
  endif

  if has_key(a:screen, 'prompt')
    call s:ask(a:screen.prompt)
  else
    call s:close_prompt()
  endif
endfunction

" The picture beside the result of a run moves (resultanim.go): the step
" shown (-1 for none yet), its timer, and the size of the window that the
" screen was drawn for.
let s:result = #{step: -1, timer: -1, size: {}}

" The screen drawn in the current buffer has such a picture, or not ({moves}).
" Drawn again (resized, say), the picture goes on from its step.
function! s:result_start(moves) abort
  call timer_stop(s:result.timer)
  if !a:moves || !s:option('effects')
    let s:result = #{step: -1, timer: -1, size: {}}
    return
  endif
  let s:result.size = s:size()
  let step = max([s:result.step, 0])
  if s:result_show(bufnr('%'), -1, step)
    let s:result.timer = timer_start(s:picture_wait, {-> s:result_tick()}, #{repeat: -1})
  endif
endfunction

" Show the step {to} of the picture in the buffer {bufnr}, which shows the
" step {from} (-1: the still one); whether it could.
function! s:result_show(bufnr, from, to) abort
  try
    let change = s:request('result_step', s:result.size, a:from, a:to)
    let s:result.step = a:to
    if !empty(change.lines)
      call s:apply_change(a:bufnr, change)
    endif
  catch
    call timer_stop(s:result.timer)
    return v:false
  endtry
  return v:true
endfunction

function! s:result_tick() abort
  let bufnr = bufnr('goda-rogue://game')
  if bufnr < 0 || empty(win_findbuf(bufnr))
    call timer_stop(s:result.timer)
    return
  endif
  " While a menu waits, or input() for the game, but not while something
  " else is typed on the command line or selected.
  if bufwinid(bufnr) < 0 || mode(1) !=# 'n' && getcmdtype() !=# '@'
    return
  endif
  if s:result_show(bufnr, s:result.step, s:result.step + 1)
    redraw
  endif
endfunction

" ---------------------------------------------------------------------------
" Prompts: the choices the game asks for (which item, what to do with it).
" They are shown in a menu (s:open_menu), or by the option prompt_func; the
" answer goes back as the action "choose" (the index from 0) or "back" (to
" the prompt it was opened from, if any).

" The popup of the prompt (Vim).
let s:prompt = -1

" The timer of a prompt asked once the current action is over (s:later),
" or -1.
let s:later_timer = -1

" Call {Fn} once the current action is over: input() and getcharstr() do not
" wait for an answer inside win_execute().  A prompt closed before then
" (answered by a key of the game, or followed by another) is not asked:
" s:close_prompt() stops the timer.  Else the input() came later, at the
" next wait of the editor, for a prompt already gone: in a headless Neovim,
" it never returned (e2e).
function! s:later(Fn) abort
  call s:close_prompt()
  let s:later_timer = timer_start(0, {-> s:run_later(a:Fn)})
endfunction

function! s:run_later(Fn) abort
  let s:later_timer = -1
  call a:Fn()
endfunction

function! s:ask(prompt) abort
  let winid = win_getid()
  if get(a:prompt, 'input', v:false)
    call s:input_text(a:prompt, winid)
    return
  endif
  if has_key(a:prompt, 'picture')
    call s:show_picture(a:prompt.picture)
  endif
  if get(a:prompt, 'multi', v:false)
    call s:select_many(a:prompt.title, a:prompt.choices,
          \ {idx -> goda_rogue#_answer(winid, idx)}, get(a:prompt, 'cancel', ''))
    return
  endif
  call s:select(a:prompt.title, a:prompt.choices,
        \ {idx -> goda_rogue#_answer(winid, idx)}, get(a:prompt, 'cancel', ''),
        \ get(a:prompt, 'groups', []))
endfunction

" The window of the picture of the prompt shown (a popup in Vim, a floating
" window in Neovim), -1 for none, and the size of its lines.
let s:picture = #{win: -1, width: 0, height: 0, step: 0, timer: -1, small: {}}

" What changes of {picture} from the step {from} (-1: all of it) to {to}.
function! s:picture_step(picture, from, to) abort
  return s:request('picture_step', a:picture.name, a:picture.element,
        \ a:picture.group, a:from, a:to)
endfunction

" Show the next step of {picture} in the buffer {bufnr} of its window.
function! s:picture_tick(picture, bufnr) abort
  if mode() ==# 'r'
    return
  endif
  try
    let change = s:picture_step(a:picture, s:picture.step, s:picture.step + 1)
    let s:picture.step += 1
    if !empty(change.lines)
      call s:apply_change(a:bufnr, change)
      redraw
    endif
  catch
    call timer_stop(s:picture.timer)
  endtry
endfunction

" Show {picture} ({lines, group, highlights}) of a prompt, over the map: in its middle
" until the window of the menus places it above itself (s:over_map_place).
" With no room for it, its {small} one.
function! s:show_picture(picture) abort
  call s:close_picture()
  let picture = a:picture
  let moves = s:option('effects') && has_key(picture, 'name')
  if moves
    " (A copy: the items of msgpackparse() may be read-only by chance in
    " Neovim, which leaves their flags unset.)
    let picture = extend(copy(s:picture_step(picture, -1, 0)), picture, 'keep')
    let picture.lines = map(copy(picture.lines), 'v:val.text')
  endif
  " (It covers whole tiles of the map, as the windows of s:draw_float.)
  let width = max(map(copy(picture.lines), 'strwidth(v:val)'))
  let width += width % 2
  let height = len(picture.lines)
  if has('nvim')
    let buf = nvim_create_buf(v:false, v:true)
    call nvim_buf_set_lines(buf, 0, -1, v:true, picture.lines)
    let win = nvim_open_win(buf, v:false, #{relative: 'editor',
          \ row: 0, col: 0, width: width, height: height, style: 'minimal',
          \ border: 'single', focusable: v:false, zindex: 60,
          \ noautocmd: v:true})
    call nvim_set_option_value('bufhidden', 'wipe', #{buf: buf})
    call nvim_set_option_value('winblend', 0, #{win: win})
    call nvim_set_option_value('winhighlight',
          \ 'NormalFloat:' . picture.group, #{win: win})
  else
    let win = popup_create(picture.lines, #{border: [], zindex: 60,
          \ highlight: picture.group, borderhighlight: ['Normal']})
  endif
  call s:highlight_buffer(winbufnr(win), get(picture, 'highlights', {}))
  let s:picture = #{win: win, width: width, height: height, step: 0, timer: -1,
        \ small: get(picture, 'small', {})}
  if moves
    let s:picture.timer = timer_start(s:picture_wait,
          \ {-> s:picture_tick(a:picture, winbufnr(win))}, #{repeat: -1})
  endif
  let place = s:picture_place(0, 0)
  if !empty(place)
    call s:move_picture(place)
  elseif !s:smaller_picture()
    call s:close_picture()
  endif
endfunction

" Show the smaller one of the picture shown in its place; false for none.
function! s:smaller_picture() abort
  let small = s:picture.small
  if !empty(small)
    call s:show_picture(small)
  endif
  return !empty(small)
endfunction

" The place of the picture with a window of the menus {h} lines and {w}
" cells inside its border under it, over the map of the game, both in its
" middle: {row, col, border, menu_row}, the screen rows and columns of
" their top left corners (from 1).  The picture has no border where there
" is no room for it; {} where there is none for the picture.
function! s:picture_place(h, w) abort
  let [first, rows, wincol, wincols] = s:map_area()
  let menu = a:h > 0 ? a:h + 2 : 0
  let spare = rows - s:picture.height - menu
  let border = spare >= 2
  if spare < 0 || max([s:picture.width + 2, a:w + 2]) > wincols
    return {}
  endif
  let row = first + (spare - 2 * border) / 2
  return #{row: row, border: border,
        \ col: wincol + (wincols - s:picture.width - 2 * border) / 4 * 2,
        \ menu_row: row + s:picture.height + 2 * border}
endfunction

function! s:move_picture(place) abort
  let win = s:picture.win
  if has('nvim')
    call nvim_win_set_config(win, #{relative: 'editor',
          \ row: a:place.row - 1, col: a:place.col - 1,
          \ border: a:place.border ? 'single' : 'none'})
  else
    call popup_setoptions(win, #{border: a:place.border ? [] : [0, 0, 0, 0]})
    call popup_move(win, #{line: a:place.row, col: a:place.col,
          \ pos: 'topleft', minwidth: s:picture.width})
  endif
endfunction

function! s:close_picture() abort
  let win = s:picture.win
  let s:picture.win = -1
  call timer_stop(s:picture.timer)
  if win < 0
    return
  endif
  if has('nvim')
    if nvim_win_is_valid(win)
      call nvim_win_close(win, v:true)
    endif
  else
    call popup_close(win)
  endif
endfunction

" Ask for a text ({prompt}.input: a name), starting with {prompt}.default,
" completing {prompt}.complete if any (the scroll of 白紙: the scrolls
" known): with the option prompt_func (#{title, input: v:true, default,
" complete}, whose callback gets the text, or v:null to cancel), else on
" the command line.  The answer goes back as the action "name", or
" "cancel".
function! s:input_text(prompt, winid) abort
  call s:ask_text(a:prompt, {text -> goda_rogue#_answer_text(a:winid, text)})
endfunction

" Ask for a text with {prompt} (its title, default, complete and file): with
" the option prompt_func, else on the command line.  {callback} gets the
" text, or v:null when cancelled.  (For the game and for the menus.)
function! s:ask_text(prompt, callback) abort
  let default = get(a:prompt, 'default', '')
  let complete = get(a:prompt, 'complete', [])
  let file = get(a:prompt, 'file', v:false)
  if !empty(s:option('prompt_func'))
    call call(s:option('prompt_func'),
          \ [#{title: a:prompt.title, input: v:true, default: default,
          \    complete: complete, file: file}, a:callback])
    return
  endif
  let Callback = a:callback
  call s:later({-> Callback(s:read_text(a:prompt.title, default, complete, file))})
endfunction

" The texts the command line completes (s:read_text).
let s:complete = []

" The text typed after {title} (v:null when cancelled with <Esc>), with
" <Tab> completing {complete} if not empty, or the names of files if {file}
" (then an empty text cancels too: input() does not tell <Esc>).
function! s:read_text(title, default, complete = [], file = v:false) abort
  redraw
  if a:file
    let text = input(a:title . ': ', a:default, 'file')
    call s:clear_cmdline()
    return empty(text) ? v:null : text
  endif
  if !empty(a:complete)
    let s:complete = a:complete
    let text = input(a:title . ': ', a:default,
          \ 'customlist,goda_rogue#_complete_text')
    call s:clear_cmdline()
    return empty(text) ? v:null : text
  endif
  let cancel = "\x01"
  let text = inputdialog(a:title . ': ', a:default, cancel)
  call s:clear_cmdline()
  return text ==# cancel ? v:null : text
endfunction

" Complete {arglead} with the texts of s:complete that have it (anywhere:
" "識別" finds 識別の巻物).
function! goda_rogue#_complete_text(arglead, cmdline, cursorpos) abort
  return filter(copy(s:complete), {_, v -> stridx(v, a:arglead) >= 0})
endfunction

" Answer the text prompt shown in the window {winid} with {text} (v:null
" to cancel).
function! goda_rogue#_answer_text(winid, text) abort
  let cmd = a:text is v:null
        \ ? 'call goda_rogue#do("cancel")'
        \ : printf('call goda_rogue#do("name", %s)', string(a:text))
  call win_execute(a:winid, cmd)
endfunction

" Ask to choose some of {choices} in the menu of s:select, where <Tab> marks
" several (s:menu_key).  {callback} gets the choices, from 1, as a |List| (a
" Number when one is chosen; 0 or [] for none).
function! s:select_many(title, choices, callback, cancel = '') abort
  let s:on_select = a:callback
  if !empty(s:option('prompt_func'))
    call call(s:option('prompt_func'),
          \ [#{title: a:title, choices: a:choices, multi: v:true},
          \ {idx -> s:selected(idx)}])
    return
  endif
  call s:open_menu(a:title, a:choices, a:cancel, [], #{marked: []})
endfunction

" The key {key} typed in the menu {winid}: what it is answered with (a line,
" 0 or less for none, or the |List| of the choices marked), or v:null while
" it stays open.  The keys are those of popup_menu(), q as <Esc>, and where
" several can be chosen, <Tab> to mark the choice under the cursor (or to
" take its mark off) and go to the next.  What chooses takes the marked
" ones, in the order they were marked (the first put in a pot of synthesis
" is the base), or the one under the cursor if none is.
function! s:menu_key(winid, key) abort
  let line = line('.', a:winid)
  let last = line('$', a:winid)
  let marked = get(s:menu_win, 'marked', [])
  if index(["\<CR>", ' '], a:key) >= 0
    return empty(marked) ? line : copy(marked)
  elseif index(['q', 'x', "\<Esc>", "\<C-c>"], a:key) >= 0
    return 0
  elseif index(['j', "\<Down>", "\<C-n>"], a:key) >= 0
    let line = line < last ? line + 1 : 1
  elseif index(['k', "\<Up>", "\<C-p>"], a:key) >= 0
    let line = line > 1 ? line - 1 : last
  elseif a:key ==# "\<Tab>" && has_key(s:menu_win, 'marked')
    let n = s:menu_choice(line)
    let i = index(marked, n)
    if i < 0
      call add(marked, n)
    else
      call remove(marked, i)
    endif
    call s:place_menu()
    let next = index(s:menu_win.from, n)
    let line = next >= 0 ? next + 1 : line
  else
    return v:null
  endif
  call win_execute(a:winid, 'call cursor(' . line . ', 1)')
  call s:show_menu_cursor()
  redraw
  return v:null
endfunction

" The filter of the menu of Vim.
function! s:menu_filter(winid, key) abort
  let answer = s:menu_key(a:winid, a:key)
  if answer isnot v:null
    call popup_close(a:winid, answer)
    if !empty(s:menu_win)
      " Drawn now: once this menu is gone, Vim clears the command line,
      " where the next one told its keys.
      redraw
      call s:menu_help()
    endif
  endif
  return 1
endfunction

" Whether {choices} are being asked for under {title} already: the game
" drawn again (the screen resized) asks once more, and a second menu over
" the first left the windows of both in Neovim, or lost the marks.
function! s:is_asked(title, choices) abort
  return !empty(s:menu_win) && s:menu_win.asked ==# a:title
        \ && s:menu_win.choices == a:choices
        \ && (has('nvim') || !empty(popup_getpos(s:menu_win.win)))
endfunction

" The window of the menu open (s:open_menu), {} for none: its window ID,
" what it shows (title, choices, groups), the title asked with (asked), what
" no choice does (cancel), the message told instead of its keys (note), the
" cells beside its lines inside its border (pad), its lines and the choice,
" from 0, that each is from (s:menu_lines), and the choices marked, from 1,
" if several can be (s:menu_key).
let s:menu_win = {}

" The widest a line of the menus is, in cells, if there is room to fold the
" longer ones: across a wide screen, they are hard to read.
let s:menu_width = 100

" Place the window of the menus for the size of the screen: under the
" title screen or in the middle (s:prompt_row), again when the screen is
" resized (Shougo 2026-12-06).
function! s:place_menu() abort
  if empty(s:menu_win)
    return
  endif
  let win = s:menu_win.win
  if has('nvim') ? !nvim_win_is_valid(win) : empty(popup_getpos(win))
    return
  endif
  let [lines, w] = s:set_menu_lines()
  let h = max([min([len(lines), &lines - 5]), 1])
  " Its width with its border: it covers whole tiles of the map, as the
  " windows of s:draw_float (over half of one, Vim left there what a window
  " closed before had shown).
  let outer = w + s:menu_win.pad + 2
  let row = s:prompt_row(h)
  " (The screen column of its left border, from 1.)
  let col = 0
  if row == 0
    let [row, col] = s:over_map_place(h, outer - 2)
  endif
  if col == 0
    let col = max([(&columns - outer) / 2 + 1, 1])
  endif
  let col = s:on_tile(col)
  if has('nvim')
    call nvim_win_set_config(win, #{relative: 'editor',
          \ row: row > 0 ? row - 1 : max([(&lines - h) / 2 - 1, 0]),
          \ col: col - 1, width: w, height: h})
  else
    call popup_move(win, #{pos: 'topleft', col: col,
          \ line: row > 0 ? row : max([(&lines - h - 2) / 2 + 1, 1]),
          \ minwidth: w, maxheight: h})
    call s:patch_edges(win)
  endif
  call s:show_menu_cursor()
  redraw
  call s:menu_help()
endfunction

" The popups over the halves left of wide characters half covered by the
" menu (Vim).
let s:edges = []

" The window whose edges they are, its place and the size of the screen.
let s:edges_place = []

" Hide what is left of the wide characters half covered by the popup {win} at
" its left and right edges: Vim draws a space there, without the color of the
" background. Over the map there is none (s:on_tile), but a menu too high
" for it covers the text under it too, or a window beside the game.
function! s:patch_edges(win) abort
  let pos = popup_getpos(a:win)
  let place = [a:win, pos.line, pos.col, pos.width, pos.height, &columns, &lines]
  if place == s:edges_place
    " (Not hidden for nothing: a choice was marked.)
    return
  endif
  call s:close_edges()
  let s:edges_place = place
  " What is under it, on the screen.
  call popup_hide(a:win)
  redraw
  let right = pos.col + pos.width + pos.scrollbar
  for [from, col] in [[pos.col - 1, pos.col - 1], [right - 1, right]]
    if from < 1 || right > &columns
      continue
    endif
    " (One a row: with a "mask", Vim cut the tiles of the other rows. A
    " no-break space: Vim took a plain one for drawn already.)
    for row in range(pos.line, pos.line + pos.height - 1)
      if s:is_split(row, from)
        call add(s:edges, popup_create("\u00a0", #{pos: 'topleft', line: row,
              \ col: col, highlight: 'Normal', zindex: 100}))
      endif
    endfor
  endfor
  call popup_show(a:win)
endfunction

" Whether a wide character of the screen row {row} begins at the column {col}
" (counted from the first: its second cell gives the character too).
function! s:is_split(row, col) abort
  let c = 1
  while c < a:col
    let c += max([strdisplaywidth(screenstring(a:row, c)), 1])
  endwhile
  return c == a:col && strdisplaywidth(screenstring(a:row, c)) > 1
endfunction

function! s:close_edges() abort
  for win in s:edges
    call popup_close(win)
  endfor
  let s:edges = []
  let s:edges_place = []
endfunction

" The screen column {col} (from 1), or the one before it, where a tile of
" the map of the game shown begins: they are two cells wide.
function! s:on_tile(col) abort
  let winid = get(win_findbuf(bufnr('goda-rogue://game')), 0, -1)
  if winid < 0
    return a:col
  endif
  let info = getwininfo(winid)[0]
  let start = info.wincol + info.textoff
  return a:col > 1 && (a:col - start) % 2 != 0 ? a:col - 1 : a:col
endfunction

" Set the lines of the window of the menus, folded for the size of the
" screen: the lines, and their width in cells.
function! s:set_menu_lines() abort
  let m = s:menu_win
  let [_, rows, _, _] = s:map_area()
  let rows = min([&lines - 5] + (rows > 2 ? [rows - 2] : []))
  " (With the border and the pad, an even number of cells.)
  let room = max([(&columns - 2) / 2 * 2 - m.pad, 2])
  let [lines, from] = s:menu_lines(m, min([room, s:menu_width]))
  if len(lines) > rows
    " Too high: as wide as the screen, less the scroll bar of a popup.
    let room -= has('nvim') ? 0 : 2
    let [lines, from] = s:menu_lines(m, room)
  endif
  let w = max(map(copy(lines), 'strdisplaywidth(v:val)')
        \ + [min([strdisplaywidth(m.title) + 2, room])])
  let w += w % 2
  if !has('nvim') && len(lines) > &lines - 5
    " The scroll bar is a cell more.
    let w += 1
  endif
  if lines != m.lines
    let m.lines = lines
    let m.from = from
    if has('nvim')
      call nvim_buf_set_lines(winbufnr(m.win), 0, -1, v:true, lines)
    else
      call popup_settext(m.win, lines)
    endif
    call s:color_glyphs()
  endif
  return [lines, w]
endfunction

" The lines of the choices of the menu {menu}, with their places among the
" marked if several can be,
" of {width} cells at most, and the choice, from 0, that each is from. What
" goes on under a choice is indented.
function! s:menu_lines(menu, width) abort
  let lines = []
  let from = []
  for i in range(len(a:menu.choices))
    let text = a:menu.choices[i]
    if has_key(a:menu, 'marked')
      let place = index(a:menu.marked, i + 1) + 1
      let text = printf('%2s %s', place > 0 ? place : '', text)
    endif
    let folded = s:fold(text, a:width, has_key(a:menu, 'marked') ? 3 : 2)
    call extend(lines, folded)
    call extend(from, repeat([i], len(folded)))
  endfor
  return [lines, from]
endfunction

" Cut {text} in lines of {width} cells at most, those after the first
" indented by {indent}: not inside a word, nor before a closing mark, nor
" after an opening one, where it can.
function! s:fold(text, width, indent) abort
  if strdisplaywidth(a:text) <= a:width || a:width < a:indent + 8
    return [a:text]
  endif
  let lines = []
  let indent = ''
  let chars = split(a:text, '\zs')
  while !empty(chars)
    let w = strdisplaywidth(indent)
    let n = 0
    while n < len(chars) && w + strdisplaywidth(chars[n]) <= a:width
      let w += strdisplaywidth(chars[n])
      let n += 1
    endwhile
    let cut = n
    if n < len(chars)
      while cut > n / 2 && !s:can_fold(chars[cut - 1], chars[cut])
        let cut -= 1
      endwhile
      let cut = cut > n / 2 ? cut : n
    endif
    call add(lines, indent . substitute(join(chars[: cut - 1], ''), ' \+$', '', ''))
    let chars = chars[cut :]
    while !empty(chars) && chars[0] ==# ' '
      call remove(chars, 0)
    endwhile
    let indent = repeat(' ', a:indent)
  endwhile
  return lines
endfunction

" Whether a line can end with the character {a}, the next beginning with {b}.
function! s:can_fold(a, b) abort
  return a:a ==# ' ' || a:b ==# ' '
        \ || stridx('、。，．・：；！？ー）」』】〉》〕…', a:b) < 0
        \ && stridx('（「『【〈《〔', a:a) < 0
        \ && (a:a !~# '^[!-~]$' || a:b !~# '^[!-~]$')
endfunction

" The place of a window of the menus {h} lines and {w} cells inside its
" border, over the map of the game shown, in its middle: the screen row
" and column of its top left corner, the border's (from 1); [0, 0] when
" it does not fit there, or no game is shown. Not in the middle of the
" screen: in a game window made shorter by others (the log, a memo), the
" status line under the map came up into it (Muse's play: the 13 items
" over the turns, with the window 38 lines high or less).
function! s:over_map_place(h, w) abort
  let [first, rows, wincol, wincols] = s:map_area()
  if s:picture.win >= 0
    let place = s:picture_place(a:h, a:w)
    if !empty(place)
      call s:move_picture(place)
      return [place.menu_row, wincol + (wincols - a:w - 2) / 2]
    endif
    " No room for both: a smaller one, or the text goes first.
    if s:smaller_picture()
      return s:over_map_place(a:h, a:w)
    endif
    call s:close_picture()
  endif
  if a:h + 2 > rows || a:w + 2 > wincols
    return [0, 0]
  endif
  let row = first + (rows - a:h - 2) / 2
  " Under the picture beside the result of a run, if it fits there.
  let under = first - s:over_map + s:picture_end
  if s:picture_end > 0 && under + a:h + 2 <= first + rows
    let row = max([row, under])
  endif
  return [row, wincol + (wincols - a:w - 2) / 2]
endfunction

" Where the map of the game shown is on the screen: its first row (from
" 1), how many rows, its first column and how many; no rows for no game.
function! s:map_area() abort
  let winid = get(win_findbuf(bufnr('goda-rogue://game')), 0, -1)
  if winid < 0
    return [0, 0, 0, 0]
  endif
  let info = getwininfo(winid)[0]
  " (The rows of the map, as s:draw_float.)
  let shown = min([info.height, line('$', winid)])
  return [info.winrow + s:over_map, shown - s:under_map - s:over_map,
        \ info.wincol, info.width]
endfunction

" Redraw, and empty the command line: a question answered stayed on it,
" as if it still waited (Muse's play).
function! s:clear_cmdline() abort
  redraw
  echo ''
endfunction

" Ask to choose one of {choices} in a menu; {callback} gets the choice, from
" 1 (0 or less for none).  [cancel] is what none does, as the menu tells
" (s:menu_help): "quit" leaves the menus before a run, "back" goes back a
" menu; else the prompt is closed.
function! s:select(title, choices, callback, cancel = '', groups = []) abort
  let s:on_select = a:callback
  if !empty(s:option('prompt_func'))
    call call(s:option('prompt_func'),
          \ [#{title: a:title, choices: a:choices, cancel: a:cancel,
          \    groups: a:groups},
          \  {idx -> s:selected(idx)}])
    return
  endif
  call s:open_menu(a:title, a:choices, a:cancel, a:groups)
endfunction

" Open the menu to choose of {choices}, with a cursor and the same keys in
" Vim and in Neovim; [menu] is added to s:menu_win.
function! s:open_menu(title, choices, cancel, groups, menu = {}) abort
  if s:is_asked(a:title, a:choices)
    return
  endif
  let menu = extend(#{asked: a:title, choices: a:choices, groups: a:groups,
        \ title: a:title . (has_key(a:menu, 'marked') ? s:tr('（Tab で複数）') : ''),
        \ cancel: a:cancel, note: s:menu_note,
        \ pad: 0, lines: [], from: []}, a:menu)
  let s:menu_note = ''
  if has('nvim')
    " Once the current action is over (s:later).  Not vim.ui.select(): the
    " default prints the list as messages (a long one broke), and one set
    " by a plugin could not be called off once asked (Shougo 2026-12-06:
    " g:goda_rogue#prompt_func for another UI).
    call s:later({-> s:selected(s:float_menu(menu))})
    return
  endif
  call s:close_prompt()
  " The screen under the menu before, first: drawn over the half of a wide
  " character of it, Vim left the other half as it was.
  redraw
  let s:prompt = popup_menu('', #{
        \ title: ' ' . menu.title . ' ',
        \ filter: function('s:menu_filter'),
        \ callback: {id, line -> s:menu_closed(id, line)},
        \ })
  let s:menu_win = extend(menu, #{win: s:prompt, pad: 2})
  call s:place_menu()
endfunction

" A message told as the next menu opens, or "".
let s:menu_note = ''

" Highlight the line of the cursor of the menu in Neovim, as popup_menu()
" does in Vim, and scroll to it. (Not by 'cursorline': Neovim left it where
" it was as the cursor moved, and did not scroll, the window not being the
" current one.)
function! s:show_menu_cursor() abort
  if !has('nvim')
    return
  endif
  let win = s:menu_win.win
  let buf = winbufnr(win)
  let line = line('.', win)
  let ns = nvim_create_namespace('goda-rogue-menu')
  call nvim_buf_clear_namespace(buf, ns, 0, -1)
  call nvim_buf_set_extmark(buf, ns, line - 1, 0, #{line_hl_group: 'PmenuSel'})
  let info = getwininfo(win)[0]
  let top = min([max([info.topline, line - info.height + 1]), line])
  call win_execute(win, 'call winrestview(#{topline: ' . top . '})')
endfunction

" Tell the keys of the menu open on the command line, as many as there is
" room for, or the message it opened with.
function! s:menu_help() abort
  if empty(s:menu_win) || &cmdheight == 0
    return
  endif
  let help = [s:tr('Enter：決定'), s:menu_win.cancel ==# 'quit' ? s:tr('q：やめる')
        \ : s:menu_win.cancel ==# 'back' ? s:tr('q：戻る') : s:tr('q：閉じる')]
  if has_key(s:menu_win, 'marked')
    call insert(help, s:tr('Tab：印'))
  endif
  call insert(help, s:tr('j k：移動'))
  if s:menu_win.note !=# ''
    let help = [s:menu_win.note]
  endif
  " (A longer text would wait for <Enter>.)
  while strdisplaywidth(join(help, '  ')) > v:echospace && len(help) > 1
    call remove(help, 0)
  endwhile
  if strdisplaywidth(join(help, '  ')) <= v:echospace
    echo join(help, '  ')
  endif
endfunction

" The menu {menu} of Neovim, in a floating window: wait for its keys, and
" return the choice, from 1 (0 for none), or the |List| of those marked. The
" window is not entered: leaving the buffer of the game closes its windows
" and stops what plays.
function! s:float_menu(menu) abort
  let buf = nvim_create_buf(v:false, v:true)
  let win = nvim_open_win(buf, v:false, #{relative: 'editor',
        \ row: 0, col: 0, width: 1, height: 1, style: 'minimal', border: 'single',
        \ title: ' ' . a:menu.title . ' ', title_pos: 'center', focusable: v:false})
  call nvim_set_option_value('scrolloff', 0, #{win: win})
  let s:menu_win = extend(a:menu, #{win: win})
  try
    call s:place_menu()
    let answer = v:null
    while answer is v:null
      let answer = s:menu_key(win, getcharstr())
    endwhile
    return type(answer) == v:t_list ? answer : s:menu_choice(answer)
  catch /^Vim:Interrupt$/
    return 0
  finally
    let s:menu_win = {}
    if nvim_win_is_valid(win)
      call nvim_win_close(win, v:true)
    endif
    call nvim_buf_delete(buf, #{force: v:true})
    call s:clear_cmdline()
  endtry
endfunction

" The popup {id} of the menus is closed with {line}.  Hidden first: it is
" still open while its callback runs, which may show another menu.
function! s:menu_closed(id, line) abort
  call popup_hide(a:id)
  call s:close_edges()
  echo ''
  call s:selected(type(a:line) == v:t_list ? a:line : s:menu_choice(a:line))
endfunction

" The choice, from 1, of the line {line} of the popup of the menus: a long
" choice has several (0 or less, for none, as it is).
function! s:menu_choice(line) abort
  return a:line > 0 ? get(get(s:menu_win, 'from', []), a:line - 1, a:line - 1) + 1 : a:line
endfunction

" Color the glyphs the choices of the window of the menus start with, by
" its highlight groups ("" for none), as on the map (Shougo 2026-12-06).
function! s:color_glyphs() abort
  let m = s:menu_win
  if empty(m.groups)
    return
  endif
  call clearmatches(m.win)
  for i in range(min([len(m.choices), len(m.groups)]))
    if m.groups[i] ==# ''
      continue
    endif
    let n = len(strcharpart(m.choices[i], 0, 1))
    call matchaddpos(m.groups[i], [[index(m.from, i) + 1, 1, n]], 10, -1,
          \ #{window: m.win})
  endfor
endfunction

function! s:selected(idx) abort
  if !has('nvim') && get(s:menu_win, 'win', -1) == s:prompt
    let s:menu_win = {}
  endif
  if type(a:idx) == v:t_number && a:idx == -2
    " A popup closed by the game: no answer.
    return
  endif
  let s:prompt = -1
  call call(s:on_select, [a:idx])
endfunction

function! s:close_prompt() abort
  if s:later_timer >= 0
    call timer_stop(s:later_timer)
    let s:later_timer = -1
  endif
  if s:prompt >= 0 && !has('nvim')
    let id = s:prompt
    let s:prompt = -1
    " (Its callback then answers nothing: the prompt is already gone.)
    call popup_close(id, -2)
  endif
endfunction

" Answer the prompt shown in the window {winid} with the choice {idx}, from
" 1 (0 or less to cancel), or the choices of the |List| {idx} ([] to
" cancel).
function! goda_rogue#_answer(winid, idx) abort
  let idx = type(a:idx) == v:t_list ? a:idx : a:idx > 0 ? [a:idx] : []
  let cmd = !empty(idx)
        \ ? printf('call goda_rogue#do("choose", "%s")',
        \   join(map(copy(idx), 'v:val - 1'), ','))
        \ : 'call goda_rogue#do("back")'
  call win_execute(a:winid, cmd)
endfunction

" Show {log} (all the messages) in the buffer "goda-rogue://log", in a
" window under the game, with the cursor on the last message.
function! s:show_log(log) abort
  let bufnr = s:scratch('log')
  let winids = win_findbuf(bufnr)
  if empty(winids)
    execute 'belowright 10split'
    execute 'buffer' bufnr
  else
    call win_gotoid(winids[0])
  endif
  setlocal modifiable
  silent %delete _
  call setline(1, a:log)
  setlocal nomodifiable
  setlocal filetype=goda-rogue-log
  normal! G
endfunction

" Set {highlights} ({group: spans}) of the Go side in the buffer {bufnr}.
function! s:highlight_buffer(bufnr, highlights) abort
  call s:clear_highlights(a:bufnr)
  call s:add_highlights(a:bufnr, a:highlights)
endfunction

" Clear the highlights of the line {line} (0: all the lines) of the buffer.
function! s:clear_highlights(bufnr, line = 0) abort
  if has('nvim')
    call nvim_buf_clear_namespace(a:bufnr, s:ns, max([a:line - 1, 0]),
          \ a:line > 0 ? a:line : -1)
  elseif a:line > 0
    call prop_clear(a:line, a:line, #{bufnr: a:bufnr})
  else
    call prop_clear(1, getbufinfo(a:bufnr)[0].linecount, #{bufnr: a:bufnr})
  endif
endfunction

function! s:add_highlights(bufnr, highlights) abort
  call s:title_groups(a:highlights)
  if has('nvim')
    for [group, spans] in items(a:highlights)
      for s in spans
        call nvim_buf_set_extmark(a:bufnr, s:ns, s.line - 1, s.col - 1,
              \ #{end_col: s.end - 1, hl_group: group,
              \   priority: 4096 + 100 * get(s:over, group, 0)})
      endfor
    endfor
    return
  endif
  for [group, spans] in items(a:highlights)
    if empty(prop_type_get(group))
      call prop_type_add(group, #{highlight: group, combine: v:true,
            \ priority: 10 * get(s:over, group, 0)})
    endif
    call prop_add_list(#{type: group, bufnr: a:bufnr},
          \ map(copy(spans), {_, s -> [s.line, s.col, s.line, s.end]}))
  endfor
endfunction

" Show the mini-map, the items and the messages of {screen} in corners of
" the current window (the game's) away from the player (the cursor), to
" cover as little around it as possible: on the side away from it, the
" mini-map in the corner away from it, the items in the other one (or in
" that one, alone), the messages in one left free there, else on the
" side of the player, away from it up or down.
function! s:draw_floats(screen) abort
  let info = getwininfo(win_getid())[0]
  let right = wincol() <= info.width / 2
  let bottom = winline() <= info.height / 2
  if has_key(a:screen, 'minimap')
    call s:draw_float('map', a:screen.minimap.lines, ' map ',
          \ a:screen.minimap.highlights, bottom, right)
  else
    call s:close_float('map')
  endif
  if has_key(a:screen, 'items')
    let items = a:screen.items
    call s:draw_float('items', items.lines, ' ' . items.title . ' ', {},
          \ has_key(a:screen, 'minimap') ? !bottom : bottom, right)
  else
    call s:close_float('items')
  endif
  " The last messages (Shougo 2026-12-06): in a corner of the side away
  " from the player left free, else on its side, away from it up or down.
  if has_key(a:screen, 'messages')
    let msgs = a:screen.messages
    let taken = has_key(a:screen, 'minimap') + has_key(a:screen, 'items')
    let [b, r] = taken == 0 ? [bottom, right]
          \ : taken == 1 ? [!bottom, right] : [bottom, !right]
    call s:draw_float('messages', msgs.lines, ' ' . msgs.title . ' ', {}, b, r)
  else
    call s:close_float('messages')
  endif
  " What the player sees (Shougo 2026-12-07): in the next corner left
  " free, the last the one of the player.
  if has_key(a:screen, 'sights')
    let sights = a:screen.sights
    let taken = has_key(a:screen, 'minimap') + has_key(a:screen, 'items')
          \ + has_key(a:screen, 'messages')
    let [b, r] = [[bottom, right], [!bottom, right], [bottom, !right],
          \ [!bottom, !right]][taken]
    call s:draw_float('sights', sights.lines, ' ' . sights.title . ' ', {},
          \ b, r)
  else
    call s:close_float('sights')
  endif
endfunction

" The lines of the screen over the map (the top line) and under it (the
" status line and the messages: the screen tells how many, the status line
" folded), which the windows beside the game leave uncovered.
let s:over_map = 1
let s:under_map = 4

" The last line of the picture beside the result of a run, 0 for none.
let s:picture_end = 0

" Show the window {name} with {lines}, {title} and {highlights} in a corner
" of the map in the current window.
function! s:draw_float(name, lines, title, highlights, bottom, right) abort
  let winid = get(s:floats, a:name, -1)
  let info = getwininfo(win_getid())[0]
  " (The rows of the top and the bottom of the map, from 0: of the lines
  " of the screen, which may end before the window does, the map being
  " no taller than the floor; under them, the windows covered the status
  " line, Muse's play at 200x55.)
  let top = s:over_map
  let shown = min([info.height, line('$')])
  let bottom = max([shown - s:under_map, top + 1])
  " It stays over the map, its border included: in a window made smaller
  " (a memo opened under the game, issue #4), it would cover the windows
  " around. The lines that do not fit end in "…"; with no room, none.
  let room = bottom - top - 2
  if room < 1
    call s:close_float(a:name)
    return
  endif
  let lines = a:lines
  let highlights = a:highlights
  if len(lines) > room
    let lines = (room > 1 ? lines[: room - 2] : []) + ['…']
    let highlights = map(copy(highlights),
          \ {_, spans -> filter(copy(spans), {_, s -> s.line < room})})
  endif
  " The window covers whole tiles of the map (two cells each), so that
  " its border is never over half of one: some terminals then clear the
  " whole tile, the border with it. A tile starts on an even column of
  " the text, which a horizontal scroll shifts.
  let width = max(map(copy(a:lines), 'strwidth(v:val)') + [strwidth(a:title)])
  " (With its border, an even number of cells.)
  let width += width % 2
  let shift = winsaveview().leftcol % 2
  if a:right
    let edge = info.width
    if (edge - info.textoff + shift) % 2 != 0
      let edge -= 1
    endif
    let left = max([edge - (width + 2), 0])
  else
    let left = info.textoff + shift
  endif
  if has('nvim')
    let buf = get(s:float_bufs, a:name, -1)
    if buf < 0 || !nvim_buf_is_valid(buf)
      let buf = nvim_create_buf(v:false, v:true)
      let s:float_bufs[a:name] = buf
    endif
    call nvim_buf_set_lines(buf, 0, -1, v:true, lines)
    " (Placed again every time: the window may have been resized.)
    let config = #{
          \ relative: 'win', win: win_getid(),
          \ anchor: (a:bottom ? 'S' : 'N') . 'W',
          \ row: a:bottom ? bottom : top, col: left,
          \ width: width,
          \ height: len(lines),
          \ border: 'single', title: a:title,
          \ }
    if winid < 0 || !nvim_win_is_valid(winid)
      " (noautocmd: opening it leaves the game buffer for a moment, and
      " leaving it closes the windows.)
      let s:floats[a:name] = nvim_open_win(buf, v:false, extend(config,
            \ #{style: 'minimal', focusable: v:false, zindex: 50, noautocmd: v:true}))
    else
      call nvim_win_set_config(winid, config)
    endif
    " Not see-through: with 'winblend' (the user's), the map shows in
    " its empty cells, and wide tiles break its border.
    call nvim_set_option_value('winblend', 0, #{win: s:floats[a:name]})
    call s:highlight_buffer(buf, highlights)
    return
  endif
  let pos = #{
        \ line: a:bottom ? info.winrow + bottom - 1 : info.winrow + top,
        \ col: info.wincol + left,
        \ pos: (a:bottom ? 'bot' : 'top') . 'left',
        \ minwidth: width, maxwidth: width,
        \ }
  if winid < 0 || empty(popup_getpos(winid))
    let winid = popup_create(lines, extend(#{
          \ border: [], title: a:title, highlight: 'Normal', zindex: 50,
          \ }, pos))
    let s:floats[a:name] = winid
  else
    call popup_settext(winid, lines)
    call popup_setoptions(winid, #{title: a:title})
    call popup_move(winid, pos)
  endif
  call s:highlight_buffer(winbufnr(winid), highlights)
endfunction

function! s:close_float(name) abort
  if !has_key(s:floats, a:name)
    return
  endif
  let winid = remove(s:floats, a:name)
  if has('nvim')
    if nvim_win_is_valid(winid)
      call nvim_win_close(winid, v:true)
    endif
  else
    call popup_close(winid)
  endif
endfunction

function! s:close_floats() abort
  call s:close_picture()
  for name in keys(s:floats)
    call s:close_float(name)
  endfor
endfunction

" Draw the game again in every window that shows it, for its new size.
function! s:redraw_all() abort
  " The title screen, for the new size of its windows.
  let title = bufnr('goda-rogue://title')
  if title > 0
    for winid in win_findbuf(title)
      call win_execute(winid, 'call goda_rogue#_draw_title()')
    endfor
  endif
  " The window of the menus, for the new size of the screen.
  call s:place_menu()
  let bufnr = bufnr('goda-rogue://game')
  if bufnr < 0 || !goda#is_running('rogue')
    return
  endif
  for winid in win_findbuf(bufnr)
    call win_execute(winid, 'call goda_rogue#do("redraw")')
  endfor
  " Again, over the map as it is now, once the resize is over: while a
  " question waits on the command line, Neovim clears the screen after this.
  if !empty(s:menu_win)
    call timer_start(0, {-> s:place_menu()})
  endif
endfunction

function! s:print_error(msg) abort
  echohl ErrorMsg
  for line in split(a:msg, "\n")
    echomsg line =~# '^goda' ? line : '[goda-rogue] ' . line
  endfor
  echohl None
endfunction
