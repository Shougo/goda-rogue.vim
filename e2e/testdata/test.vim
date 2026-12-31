" The end-to-end scenario: the game in a real Vim or Neovim. Failures go to
" $GODA_ROGUE_RESULT; it says "ok" at the end.

set nocompatible
set encoding=utf-8
set nomore
syntax on
let s:errors = []
let s:result = $GODA_ROGUE_RESULT

execute 'set runtimepath^=' . fnameescape($GODA_VIM_DIR)
execute 'set runtimepath^=' . fnameescape($GODA_ROGUE_DIR)
let g:goda_rogue#binary = $GODA_ROGUE_BINARY
" The replays go to a temporary directory.
let g:goda_rogue#data_dir = tempname()
" No reading of the keys typed ahead when an enemy comes into sight: in
" silent mode, getchar() reads the script's input.
let g:goda_rogue#alert_wait = -1
" Nor the traces, which a key skips.
if !has('nvim')
  call goda_rogue#set_option('effects', v:false)
endif

function! s:check(name, got, want) abort
  if a:got !=# a:want
    call add(s:errors, printf('%s: got %s, want %s', a:name, string(a:got), string(a:want)))
  endif
endfunction

" The highlight groups of the line {lnum}: [[col, end, group]].
function! s:highlights(lnum) abort
  if has('nvim')
    let ns = nvim_get_namespaces()['goda-rogue']
    return map(nvim_buf_get_extmarks(0, ns, [a:lnum - 1, 0], [a:lnum - 1, -1], #{details: v:true}),
          \ {_, m -> [m[2] + 1, m[3].end_col + 1, m[3].hl_group]})
  endif
  return map(prop_list(a:lnum), {_, p -> [p.col, p.col + p.length, p.type]})
endfunction

function! s:all_groups() abort
  let groups = {}
  for lnum in range(1, line('$'))
    for [_, _, group] in s:highlights(lnum)
      let groups[group] = 1
    endfor
  endfor
  return sort(keys(groups))
endfunction

" The character under the cursor.
function! s:cursor_char() abort
  return strcharpart(getline('.')[col('.') - 1 :], 0, 1)
endfunction

" The lines of the window beside the game whose title matches {pattern}, or
" [] when there is none.
function! s:float_lines(pattern) abort
  return get(s:floats(a:pattern), 0, #{lines: []}).lines
endfunction

" The windows beside the game whose titles match {pattern}: their titles,
" lines, and whether they cover whole tiles of the map (from a column where
" a tile starts, an even number of cells wide, the border included).
function! s:floats(pattern) abort
  let floats = []
  let info = getwininfo(win_getid())[0]
  let shift = info.textoff - winsaveview().leftcol
  if has('nvim')
    for winid in nvim_list_wins()
      let config = nvim_win_get_config(winid)
      if config.relative !=# ''
        let title = join(map(copy(get(config, 'title', [])), 'v:val[0]'), '')
        let tiles = (float2nr(config.col) - shift) % 2 == 0 && (config.width + 2) % 2 == 0
        call add(floats, #{title: title, lines: getbufline(winbufnr(winid), 1, '$'),
              \ tiles: tiles})
      endif
    endfor
  else
    for winid in popup_list()
      let pos = popup_getpos(winid)
      let tiles = (pos.col - info.wincol - shift) % 2 == 0 && pos.width % 2 == 0
      call add(floats, #{title: get(popup_getoptions(winid), 'title', ''),
            \ lines: getbufline(winbufnr(winid), 1, '$'), tiles: tiles})
    endfor
  endif
  return filter(floats, {_, f -> f.title =~# a:pattern})
endfunction

" The lines of the mini-map window, or [] when there is none.
function! s:map_lines() abort
  return s:float_lines('^ map $')
endfunction

" The lines of the window of the items, or [] when there is none.
function! s:item_lines() abort
  return s:float_lines('^ 持ち物')
endfunction

" Under the map: the status line and three lines of messages.
function! s:status(last = line('$') - 3) abort
  return join(getline(s:status_line(a:last), a:last), '  ')
endfunction

" The first line of the status line (folded to the width of the window),
" its last on {last}.
function! s:status_line(last = line('$') - 3) abort
  let lnum = a:last
  while lnum > 1 && getline(lnum) !~# '^\%(攻撃\|Atk\) '
    let lnum -= 1
  endwhile
  return lnum
endfunction

" The messages shown (the empty lines left out).
function! s:messages() abort
  return filter(getline(line('$') - 2, '$'), {_, l -> l !=# ''})
endfunction

" The timers of the title screen (s:title_wait).
function! s:title_timers() abort
  return len(filter(timer_info(), {_, t -> t.time == 80 && t.repeat == -1}))
endfunction

function! s:start() abort
  " Without a dungeon, the game asks which, over the title screen; the
  " menus left, the buffer before it is back.
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let before = bufnr('%')
  let s:asked = {}
  call goda_rogue#set_option('effects', v:true)
  call goda_rogue#start(#{seed: 'e2e'})
  call goda_rogue#set_option('effects', has('nvim'))
  call s:check('title', bufname('%'), 'goda-rogue://title')
  call s:check('title version', match(getline(1, '$'), 'goda-rogue\.vim v' . goda_rogue#version()) >= 0, 1)
  call s:check('title corridor', match(getline(1, '$'), '主．．鼠') >= 0, 1)
  " Resized, the title screen is drawn again for the new size, with room
  " under it for the window of the menus.  (Vim in Ex mode keeps the size
  " of its window: Neovim only.)
  let [lines, columns] = [&lines, &columns]
  set lines=50 columns=120
  doautocmd VimResized
  if winheight(0) >= 40
    call s:check('title resized', prevnonblank(line('$')) + 10 <= winheight(0)
          \ && match(getline(1, '$'), '^ \{30,}') >= 0, 1)
  endif
  let &lines = lines
  let &columns = columns
  doautocmd VimResized
  " It moves while the menus wait, and no more once they are left.
  let [shown, wait] = [getline(1, '$'), 0]
  while getline(1, '$') ==# shown && wait < 100
    sleep 50m
    let wait += 1
  endwhile
  call s:check('title moves', getline(1, '$') !=# shown, 1)
  call s:check('title timer', s:title_timers(), 1)
  call s:answer(0)
  call s:check('title left', bufnr('%'), before)
  sleep 300m
  call s:check('title timer stopped', s:title_timers(), 0)
  let s:asked = {}
  call goda_rogue#start(#{seed: 'e2e'})
  call s:check('dungeon prompt', get(s:asked, 'title', ''),
        \ 'ダンジョン（goda-rogue ' . goda_rogue#version() . '）')
  call s:check('version', goda_rogue#version() =~# '^\d\+\.\d\+\.\d\++\?$', 1)
  call s:check('dungeon choice', get(s:asked, 'choices', [''])[0] =~# '^はじまりの洞窟（30F） \+★[★½☆]\{4}$', 1)
  call s:check('dungeon choice courses', get(s:asked, 'choices', ['', ''])[1] =~# '^果ての洞窟（99F） \+★[★½☆]\{4}〜★[★½☆]\{4}$', 1)
  call s:check('dungeon prompt cancel', get(s:asked, 'cancel', ''), 'quit')
  call s:answer(1)
  " Then what to do with it: its description, and back.
  call s:check('dungeon menu', get(s:asked, 'title', ''), 'はじまりの洞窟（30F）  シード e2e（版の照合なし）')
  call s:check('dungeon menu choices', get(s:asked, 'choices', []),
        \ ['冒険に出る', '縛りを選んで冒険に出る', 'シードを指定する', '説明を見る', 'Bot の冒険を見る', '戻る'])
  " No choice goes back to the dungeons (Shougo 2026-12-06).
  call s:check('dungeon menu cancel', get(s:asked, 'cancel', ''), 'back')
  call s:answer(0)
  call s:check('dungeons again', get(s:asked, 'cancel', ''), 'quit')
  " The book of the monsters, and back to the dungeons over the title screen,
  " by both keys (Shougo 2026-12-30: it went to the buffer before them).
  for key in ['q', "\<Esc>"]
    let dungeons = s:asked
    call s:answer(len(dungeons.choices))
    call s:check('zukan of the menu', bufname('%'), 'goda-rogue://zukan')
    let s:asked = {}
    call feedkeys(key, 'x')
    call s:check('title after the zukan', bufname('%'), 'goda-rogue://title')
    call s:check('dungeons after the zukan', get(s:asked, 'choices', []), dungeons.choices)
  endfor
  call s:answer(0)
  call s:check('left after the zukan', bufnr('%'), before)
  call goda_rogue#start(#{seed: 'given'})
  call s:answer(1)
  " Another seed, typed: the run below has it.
  call s:answer(3)
  call s:check('seed prompt', [get(s:asked, 'title', ''), get(s:asked, 'input', v:false), get(s:asked, 'default', '')],
        \ ['シード（空ならランダム）', v:true, 'given'])
  " (One shared of a game of other floors: refused.)
  call s:answer('e2e#cave#0.1.0#00000000')
  call s:check('seed of other floors', get(s:asked, 'title', '') =~# '^このシードでは遊べない（階が変わる。シードの版は 0\.1\.0、こちらは ', 1)
  call s:answer(1)
  call s:answer(3)
  call s:answer('e2e')
  " The challenges, and back.
  call s:answer(2)
  call s:check('courses', map(copy(get(s:asked, 'choices', [])), 'matchstr(v:val, "^[^（]*")'), ['10F', '30F', '戻る'])
  call s:answer(2)
  call s:check('challenges', get(s:asked, 'choices', ['', ''])[1] =~# '^合成なし：', 1)
  call s:answer(0)
  call s:answer(0)
  call s:check('dungeon menu from challenges', get(s:asked, 'choices', [''])[0], '冒険に出る')
  call s:answer(4)
  call s:check('dungeon description title', get(s:asked, 'title', ''), 'はじまりの洞窟（30F）')
  call s:check('dungeon description', get(s:asked, 'choices', [''])[0] =~# '^30階を目指す', 1)
  call s:check('dungeon corrections', get(s:asked, 'choices', [''])[1] =~# '^30F： 深さ補正：', 1)
  call s:answer(1)
  call s:check('dungeon menu again', get(s:asked, 'choices', [''])[0], '冒険に出る')
  " All its 30 floors, not its course.
  call s:answer(1)
  call s:answer(2)
  unlet g:goda_rogue#prompt_func
  call s:check('filetype', &filetype, 'goda-rogue')
  call s:check('modifiable', &modifiable, 0)
  " Nothing mapped: where the examples are.
  call s:check('mappings hint', execute('messages') =~# 'goda-rogue-examples', 1)

  let width = winwidth(0) - getwininfo(win_getid())[0].textoff
  let tiles = min([width / 2, 66])
  " (The status line folded: its lines after the first.)
  let folds = line('$') - 3 - s:status_line()
  let rows = min([winheight(0) - 5 - folds, 36])
  call s:check('lines', line('$'), rows + 5 + folds)
  call s:check('top line', getline(1), '1F  Lv1  HP  15/ 15             満腹 100/100%  0G')
  call s:check('hp bar', s:highlights(1), [[21, 31, 'GodaRogueHP']])
  for lnum in range(2, rows + 1)
    call s:check('tiles of ' . lnum, strdisplaywidth(getline(lnum)), tiles * 2)
    call s:check('width of ' . lnum, strdisplaywidth(getline(lnum)), tiles * 2)
  endfor
  call s:check('status', s:status() =~# '^攻撃 9（武器なし）  防御 0（盾なし）  経験値 0（次まで 14）  ちから 8/8  持ち物 0/20  ターン 0（この階 0）  歩数 0  時間 0:00:0\d  向き ↓  シード e2e$', 1)
  " (The first message: something may happen on arriving on this floor, as
  " a relic that flashes, whenever the cave's files change its floors.)
  call s:check('message', get(s:messages(), 0, ''), '1F に着いた。')

  call s:check('cursor', s:cursor_char(), '主')
  " No horizontal scroll for the user's 'sidescrolloff': the long status
  " line would be cut.
  set sidescrolloff=999
  call goda_rogue#do('redraw')
  call s:check('no side scroll', [&l:sidescrolloff, winsaveview().leftcol], [0, 0])
  set sidescrolloff=0
  call s:check('player highlight',
        \ filter(s:highlights(line('.')), {_, h -> h[0] == col('.')}),
        \ [[col('.'), col('.') + 3, 'GodaRoguePlayer']])
  let groups = s:all_groups()
  for group in ['GodaRogueWall', 'GodaRogueFloor', 'GodaRoguePlayer']
    call s:check('group ' . group, index(groups, group) >= 0, 1)
  endfor
  " Their colors, by the background (highlight.go).  (The test runs at
  " startup, -S, when OptionSet does not come by itself.)
  let bg = &background
  for [b, color] in [['dark', 73], ['light', 30]]
    let &background = b
    doautocmd <nomodeline> goda-rogue OptionSet background
    call s:check(b . ' colors', execute('highlight GodaRogueWallDefault') =~# 'ctermfg=' . color . ' ', 1)
  endfor
  call s:check('linked', execute('highlight GodaRogueWall') =~# 'links to GodaRogueWallDefault', 1)
  let &background = bg
  doautocmd <nomodeline> goda-rogue OptionSet background
  " No ally comes along from the start.
  call s:check('ally', len(filter(copy(groups), {_, g -> g =~# '^GodaRogueAlly[1-4]$'})), 0)

  let dungeons = goda_rogue#dungeons()
  call s:check('dungeons', index(map(copy(dungeons), 'v:val.id'), 'cave') >= 0, 1)
  call s:check('dungeon floors', filter(copy(dungeons), 'v:val.id ==# "cave"')[0].floors, 30)

  let first = getline(1, '$')
  messages clear
  nnoremap <buffer> . <Cmd>call goda_rogue#do('wait')<CR>
  call goda_rogue#start(#{dungeon: 'cave', seed: 'e2e'})
  call s:check('same seed', getline(1, '$'), first)
  call s:check('no mappings hint', execute('messages') =~# 'goda-rogue-examples', 0)
  nunmap <buffer> .

  " The user's dungeons: read from the data directory, as user/{name}.
  let user = g:goda_rogue#data_dir . '/dungeons'
  call mkdir(user . '/mycave', 'p')
  call writefile(["名前\tわたしの洞窟", "階数\t30", "元\tcave"], user . '/mycave/header.txt')
  call mkdir(user . '/broken', 'p')
  call writefile(["名前\t壊れた洞窟", "階数\t30", "元\tnone"], user . '/broken/header.txt')
  let dungeons = goda_rogue#dungeons()
  let mine = filter(copy(dungeons), 'v:val.id ==# "user/mycave"')
  call s:check('user dungeon', len(mine) == 1 ? mine[0].name : '', 'わたしの洞窟')
  let broken = filter(copy(dungeons), 'v:val.id ==# "user/broken"')
  call s:check('broken user dungeon', len(broken) == 1 && get(broken[0], 'error', '') !=# '', 1)
  call goda_rogue#start(#{dungeon: 'user/mycave', seed: 'e2e'})
  call s:check('user dungeon start', getline(1) =~# '^1F', 1)
  " Suspended, and the dungeon removed: it cannot be resumed, and says
  " why.
  call goda_rogue#suspend()
  call delete(user, 'rf')
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  call goda_rogue#start(#{seed: 'e2e'})
  call s:check('removed dungeon', get(s:asked, 'title', ''),
        \ '再開できない冒険があります（user/mycave：ダンジョンがない）')
  call s:check('removed dungeon message', execute('messages') =~# 'no such dungeon: no .*mycave.header\.txt', 1)
  " (A new run in the cave: the replay of the removed one goes.)
  call s:answer(2)
  call s:answer(1)
  call s:answer(1)
  call s:answer(2)
  unlet g:goda_rogue#prompt_func
  call s:check('after removed dungeon', getline(1) =~# '^1F', 1)

  " A challenge asking its number; the user's challenges, for every
  " dungeon.
  call writefile(["ID\t名前\t縛り\t説明", "hard\t合成も復活もなし\t合成なし 復活なし\t-"],
        \ g:goda_rogue#data_dir . '/challenges.txt')
  let cave = filter(goda_rogue#dungeons(), 'v:val.id ==# "cave"')[0]
  call s:check('user challenge', cave.challenges[-1].id, 'user/hard')
  " (A run of the cave to suspend: the user's dungeon is gone.)
  call goda_rogue#start(#{dungeon: 'cave', seed: 'e2e'})
  call goda_rogue#suspend()
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  call goda_rogue#start(#{seed: 'e2e'})
  if get(s:asked, 'title', '') !~# '^ダンジョン'
    call s:answer(2)
  endif
  call s:answer(1)
  call s:answer(2)
  call s:answer(2)
  let lowhp = index(map(copy(get(s:asked, 'choices', [])), 'v:val =~# "^最大HP ? 以下"'), 1)
  call s:answer(lowhp + 1)
  call s:check('challenge asks', get(s:asked, 'input', v:false), v:true)
  call s:answer('80')
  unlet g:goda_rogue#prompt_func
  call s:check('challenge number', join(getline(1, '$')) =~# '縛り：最大HP 80 以下。', 1)
  call delete(g:goda_rogue#data_dir . '/challenges.txt')

  " A problem: chosen after the dungeons, solved, and noted solved.
  call goda_rogue#suspend()
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  call goda_rogue#start(#{seed: 'e2e'})
  if get(s:asked, 'title', '') !~# '^ダンジョン'
    call s:answer(2)
  endif
  call s:check('problems choice', get(s:asked, 'choices', ['', ''])[-3], '問題を解く')
  call s:answer(len(s:asked.choices) - 2)
  call s:check('problem sets', get(s:asked, 'choices', [''])[0], 'はじめての問題（0/8）')
  call s:answer(1)
  call s:answer(2)
  unlet g:goda_rogue#prompt_func
  call s:check('problem started', join(getline(1, '$')) =~# '問題「壁の向こう」。', 1)
  for a in [['move', 'down'], ['move', 'down'], ['turn', 'right']]
    call goda_rogue#do(a[0], a[1])
  endfor
  call goda_rogue#do('inventory')
  call goda_rogue#do('choose', '0')
  call goda_rogue#do('choose', '0')
  for a in repeat([['move', 'right']], 7) + [['move', 'downright']]
    call goda_rogue#do(a[0], a[1])
  endfor
  call goda_rogue#do('stairs')
  call s:check('problem solved', join(getline(1, '$')) =~# '正解！', 1)
  call s:check('problem retry hint', join(getline(1, '$')) =~# 'goda_rogue#retry()', 1)
  call goda_rogue#retry()
  call s:check('problem retried', join(getline(1, '$')) =~# '問題「壁の向こう」。', 1)
  call s:check('problem noted', goda_rogue#problems()[0].problems[1].solved, v:true)

  " The memos: written when their window is left; the run's goes with a
  " new run, the other stays.
  let game = winnr()
  for [which, text] in [['run', 'run note'], ['all', 'every note']]
    call goda_rogue#memo(which)
    call setline(1, text)
    execute game . 'wincmd w'
  endfor
  let dir = fnamemodify(goda_rogue#last_replay(), ':h')
  call s:check('run memo', readfile(dir . '/run_memo.txt'), ['run note'])
  call s:check('memo', readfile(dir . '/memo.txt'), ['every note'])
  only

  call goda_rogue#start(#{dungeon: 'cave', seed: 'e2e'})
  call s:check('run memo gone', filereadable(dir . '/run_memo.txt'), 0)
  call s:check('memo kept', readfile(dir . '/memo.txt'), ['every note'])
endfunction

" A stand-in for the selection UI: it keeps the prompt and the function to
" answer it.
function! s:fake_prompt(prompt, answer) abort
  let s:asked = a:prompt
  let s:answer = a:answer
endfunction

function! s:items() abort
  " Walk until something is picked up (another run if the player falls).
  let dirs = ['right', 'down', 'left', 'up', 'downright', 'upleft', 'downleft', 'upright']
  for seed in range(20)
    call goda_rogue#start(#{dungeon: 'cave', seed: 'items' . seed})
    for n in range(100)
      call goda_rogue#do('dash', dirs[n % len(dirs)])
      " (Over: no more actions, which would ask what comes next.)
      if search('^  結果 ', 'nw') > 0
        break
      endif
      call goda_rogue#do('pickup')
      " (Not money: it goes to the purse.)
      if s:status() =~# '持ち物 [1-9]' || search('^  結果 ', 'nw') > 0
        break
      endif
    endfor
    if s:status() =~# '持ち物 [1-9]' && search('^  結果 ', 'nw') == 0
      break
    endif
  endfor
  call s:check('picked up', s:status() =~# '持ち物 [1-9]' && search('^  結果 ', 'nw') == 0, 1)

  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#do('inventory')
  call s:check('inventory title', get(s:asked, 'title', ''), '持ち物')
  " An icon, a column marking the equipped items, and the name.
  call s:check('inventory icon', get(s:asked, 'choices', [''])[0] =~# '^\S [ E] \S', 1)
  let name = substitute(s:asked.choices[0], '^\(\S\) [ E] ', '\1 ', '')
  call s:answer(1)
  call s:check('item prompt', s:asked.title, name)
  " (An item not identified has 名前をつける before 説明.)
  call s:check('item commands', [index(s:asked.choices, '置く') >= 0, s:asked.choices[-1]], [1, '説明'])
  let turn = s:status()
  call s:answer(0)
  call s:check('cancel', s:status(), turn)
  unlet g:goda_rogue#prompt_func

  if !has('nvim')
    " The popup menu of Vim: its choice is the answer.
    call goda_rogue#do('inventory')
    call s:check('popup', len(popup_list()), 1)
    call popup_close(popup_list()[0], 1)
    call s:check('popup item', len(popup_list()), 1)
    call goda_rogue#do('wait')
    call s:check('popup closed', popup_list(), [])
  endif
endfunction

" The menu that takes several choices, with its keys: <Tab> marks them, in
" order.
function! s:put_in_menu() abort
  let Prompt = g:goda_rogue#prompt_func
  " The {keys} typed in it, and the choices put in the pot.
  for [keys, want] in [["\<Tab>q", []], ["\<Esc>", []],
        \ ["\<CR>", [1]], ["jk\<Down>\<Up>k\<C-n>j\<Space>", [2]],
        \ ["\<Tab>\<Tab>kk\<Tab>\<CR>", [2]], ["j\<Tab>kk\<Tab>\<CR>", [2, 1]]]
    " (A pot only: the bag has things to put in it, and no room for many.)
    call goda_rogue#do('debug', 'item', 'hozon')
    call goda_rogue#do('inventory')
    " (The newest of these pots, the last.)
    call s:answer(len(s:asked.choices) - match(reverse(copy(s:asked.choices)), '保存の壺'))
    let commands = s:asked.choices
    let put = index(commands, '入れる') + 1
    call s:answer(put)
    let names = map(copy(want), {_, n -> matchstr(s:asked.choices[n - 1], '[^ ?]\+\ze?\?$')})
    call s:answer(0)
    let turn = matchstr(join(getline(1, '$')), 'ターン \d\+')
    unlet g:goda_rogue#prompt_func
    call s:answer(put)
    let g:goda_rogue#prompt_func = Prompt
    let s:asked = {}
    call feedkeys(keys, has('nvim') ? 't' : 'xt')
    if has('nvim')
      sleep 100m
    endif
    if empty(want)
      " Back to what to do with the pot, no turn passed.
      call s:check('no choice ' . strtrans(keys), [get(s:asked, 'choices', []),
            \ matchstr(join(getline(1, '$')), 'ターン \d\+')], [commands, turn])
      call goda_rogue#do('cancel')
      continue
    endif
    let said = filter(getline(1, '$'), {_, l -> l =~# 'に入れた。'})[-len(want) :]
    call s:check('put in ' . strtrans(keys), map(said, {i, l -> stridx(l, names[i]) >= 0}),
          \ repeat([1], len(want)))
  endfor
endfunction

" The menu of Neovim, its window not the current one, scrolls to its cursor
" and highlights that line.
function! s:menu_cursor() abort
  let Prompt = g:goda_rogue#prompt_func
  let lines = &lines
  set lines=12
  unlet g:goda_rogue#prompt_func
  call goda_rogue#do('inventory')
  let g:goda_rogue#prompt_func = Prompt
  let s:menu_seen = {}
  call timer_start(50, {-> s:see_menu()})
  call feedkeys('k', 't')
  sleep 200m
  call s:check('menu cursor', s:menu_seen, #{line: 1, marked: 1, shown: 1})
  call goda_rogue#do('cancel')
  let &lines = lines
endfunction

" What the menu shows after k: the last line, highlighted, on the screen.
" It is closed then.
function! s:see_menu() abort
  for win in nvim_list_wins()
    let title = get(nvim_win_get_config(win), 'title', [])
    if string(title) =~# '持ち物'
      let last = line('$', win)
      let ns = nvim_get_namespaces()['goda-rogue-menu']
      let marks = nvim_buf_get_extmarks(winbufnr(win), ns, 0, -1, {})
      let s:menu_seen = #{line: line('.', win) == last,
            \ marked: map(marks, {_, m -> m[1]}) == [last - 1],
            \ shown: getwininfo(win)[0].topline > 1 && line('w$', win) == last}
    endif
  endfor
  call feedkeys('q', 't')
endfunction

" The options (goda_rogue#set_option()), and the traces of what flies.
function! s:options() abort
  let path = tempname()
  call writefile([
        \ "ダンジョン\tcave", "階\t12", "主人公\t1,2",
        \ "持ち物\tkiya 数=5 装備", '地形',
        \ '############', '#..........#', '#..........#', '#.........>#', '############'],
        \ path)
  call goda_rogue#load_state(path)
  let Braille = {-> search('[⠁-⣿]', 'cnw') > 0}
  let Wall = {-> search('＃', 'cnw') > 0}
  call s:check('walls in braille', [Braille(), Wall()], [1, 0])
  call goda_rogue#do('turn', 'right')
  let start = reltime()
  call goda_rogue#do('shoot')
  call s:check('the trace takes time', reltimefloat(reltime(start)) > 0.1, has('nvim'))
  call s:check('shot', getline('$') =~# '落ちた' || getline(line('$') - 1) =~# '撃った', 1)
  call s:check('no trace left', search('⠶', 'cnw'), 0)

  " At once, in the run played.
  call goda_rogue#set_option(#{braille: v:false, effects: v:false})
  call s:check('no braille', [Braille(), Wall()], [0, 1])
  call goda_rogue#do('map')
  call s:check('no braille on the map', len(filter(s:map_lines(), {_, l -> l =~# '[^ -~]'})), 0)
  call goda_rogue#do('map')
  call goda_rogue#set_option('braille', v:true)
  call s:check('braille again', [Braille(), Wall()], [1, 0])
  call goda_rogue#set_option('effects', has('nvim'))
  call goda_rogue#set_option('no_such', 1)
  call s:check('no such option', execute('messages') =~# 'no such option: no_such', 1)
  messages clear
endfunction

function! s:actions() abort
  call goda_rogue#start(#{dungeon: 'cave', seed: 42, debug: v:true})
  call s:check('number seed', s:status() =~# 'シード 42$', 1)
  " The seed to share: the same dungeon from it alone.
  let shared = goda_rogue#share_seed()
  call s:check('shared seed', shared =~# '^42#cave#[0-9.]\+[^#]*#\x\{8}$', 1)
  let tiles = getline(2, 10)
  call goda_rogue#start(#{dungeon: 'cave', seed: 'other'})
  call goda_rogue#start(#{dungeon: 'cave', seed: shared})
  call s:check('start of a shared seed', [s:status() =~# 'シード 42$', getline(2, 10)], [1, tiles])
  " The checks below must not depend on the floors: the player cannot
  " fall.
  call goda_rogue#do('debug', 'invincible')

  call goda_rogue#do('turn')
  call s:check('turn to an enemy', s:status() =~# '  ターン 0（', 1)
  call goda_rogue#do('turn', 'upleft')
  call s:check('turn', s:status() =~# '  ターン 0（.*  向き ↖ ', 1)

  " A move in some direction succeeds: the turn goes on.
  for dir in ['left', 'right', 'up', 'down', 'upleft', 'upright', 'downleft', 'downright']
    call goda_rogue#do('move', dir)
    if s:status() =~# 'ターン 1（'
      break
    endif
  endfor
  call s:check('move', s:status() =~# '  ターン 1（', 1)
  call s:check('cursor after move', s:cursor_char(), '主')
  " Walked tiles show as safe.
  for dir in ['left', 'right', 'up', 'down', 'left', 'right', 'up', 'down']
    if index(s:all_groups(), 'GodaRogueFloorSafe') >= 0
      break
    endif
    call goda_rogue#do('move', dir)
  endfor
  call s:check('safe floor', index(s:all_groups(), 'GodaRogueFloorSafe') >= 0, 1)

  call goda_rogue#do('stairs')
  call s:check('no stairs', s:messages()[-1], 'ここに階段はない。')

  call s:check('facing', index(s:all_groups(), 'GodaRogueFacing') >= 0, 1)
  call goda_rogue#do('attack')
  let s:last = s:messages()[-1]
  call s:check('attack', join(s:messages()) =~# '\%(空振りした。\|仲間は攻撃しない。\|のダメージ。\|にかわされた。\)', 1)

  " The log: all the messages, in a buffer.
  let game = win_getid()
  call goda_rogue#do('log')
  call s:check('log buffer', bufname('%'), 'goda-rogue://log')
  call s:check('log buffer options', [&buftype, &buflisted, &filetype], ['nofile', 0, 'goda-rogue-log'])
  call s:check('log', index(getline(1, '$'), 'ここに階段はない。') >= 0, 1)
  call s:check('log last', getline('$'), s:last)
  close
  call win_gotoid(game)
  " The game from its first line, the status line in sight, once the log
  " is closed (it stayed scrolled: Muse's play).
  " (Scrolled as a window made smaller and back leaves it. Neovim: Vim
  " without a screen keeps the cursor line on top.)
  if has('nvim')
    call winrestview(#{topline: 5})
    call goda_rogue#do('redraw')
    call s:check('game from its first line after the log', winsaveview().topline, 1)
  endif

  " The mini-map: a popup / floating window, toggled.
  let status = s:status()
  call goda_rogue#do('map')
  call s:check('map costs no turn', s:status(), status)
  let map = s:map_lines()
  call s:check('map lines', len(map) > 0 && len(map) <= 36, 1)
  call s:check('map player', len(filter(copy(map), {_, l -> l =~# '@'})), 1)
  call s:check('map width', strwidth(get(map, 0, '')) <= 33, 1)
  call s:check('map in braille', len(filter(copy(map), {_, l -> l =~# '[⠁-⣿]'})) > 0, 1)
  " Another size, and back.
  call goda_rogue#do('map', 'ascii')
  call s:check('map ascii', len(filter(s:map_lines(), {_, l -> l =~# '[^ -~]'})), 0)
  call goda_rogue#do('map', '-')
  call goda_rogue#do('map', '-')
  call s:check('map small again', len(s:map_lines()), len(map))
  call goda_rogue#do('wait')
  call s:check('map stays', len(s:map_lines()) > 0, 1)
  call goda_rogue#do('map')
  call s:check('map closed', s:map_lines(), [])

  " Leaving the game buffer closes it, and coming back shows it again.
  call goda_rogue#do('map')
  let game = bufnr('%')
  enew
  call s:check('map closed elsewhere', s:map_lines(), [])
  execute 'buffer' game
  call s:check('map back', len(s:map_lines()) > 0, 1)
  call goda_rogue#do('map')

  " The items carried: a window too, toggled, beside the mini-map.
  let status = s:status()
  call goda_rogue#do('items')
  call s:check('items cost no turn', s:status(), status)
  call s:check('items title', get(s:floats('^ 持ち物'), 0, #{title: ''}).title =~# '^ 持ち物 \d\+/20 $', 1)
  call s:check('items lines', len(s:item_lines()) > 0, 1)
  " Over whole tiles: a border over half of one is cleared by some
  " terminals. (A fold column of one cell shifts the tiles.)
  setlocal foldcolumn=1
  call goda_rogue#do('redraw')
  call s:check('items on tiles', get(s:floats('^ 持ち物'), 0, #{tiles: 0}).tiles, 1)
  call goda_rogue#do('map')
  call s:check('map on tiles', get(s:floats('^ map $'), 0, #{tiles: 0}).tiles, 1)
  if has('nvim')
    " Not see-through, whatever 'winblend' the user gives them.
    let floats = filter(nvim_list_wins(), {_, w -> nvim_win_get_config(w).relative !=# ''})
    for winid in floats
      call setwinvar(winid, '&winblend', 30)
    endfor
    call goda_rogue#do('redraw')
    call s:check('not see-through', map(floats, {_, w -> getwinvar(w, '&winblend')}), [0, 0])
  endif
  setlocal foldcolumn=0
  call goda_rogue#do('redraw')
  call s:check('items and map', [len(s:item_lines()) > 0, len(s:map_lines()) > 0], [1, 1])
  if has('nvim')
    " A window taller than the screen (the map no taller than the
    " floor): the windows stay over the map, not over the status line
    " (Muse's play at 200x55). (Vim in Ex mode keeps the size.)
    let [lines, columns] = [&lines, &columns]
    set lines=55 columns=200
    call goda_rogue#do('redraw')
    let status_row = s:status_line() - 1
    let below = []
    for winid in filter(nvim_list_wins(), {_, w -> nvim_win_get_config(w).relative !=# ''})
      let c = nvim_win_get_config(winid)
      " (Its bottom border, from 0: an anchor at the south is under it.)
      let last = c.anchor[0] ==# 'S' ? float2nr(c.row) - 1 : float2nr(c.row) + c.height + 1
      call add(below, last >= status_row)
    endfor
    call s:check('windows over the map', below, [0, 0])
    " A menu of 13 lines, in the game window made shorter by another:
    " over the map, above the status line (Muse's play, the window 26
    " lines high: in the middle of the screen, it covered the turns).
    " (A pattern: the path has \ on Windows.)
    let sid = getscriptinfo(#{name: 'autoload[/\\]goda_rogue\.vim$'})[0].sid
    let game_win = win_getid()
    botright 26new
    call win_execute(game_win, 'resize 26')
    call win_execute(game_win, "call goda_rogue#do('redraw')")
    let [row, _] = call(printf('<SNR>%d_over_map_place', sid), [13, 30])
    let status_row = getwininfo(game_win)[0].winrow - 1
          \ + index(getbufline(winbufnr(game_win), 1, '$'),
          \   getbufline(winbufnr(game_win), 1, '$')->filter({_, l -> l =~# '^攻撃'})[0]) + 1
    call s:check('menu over the map', [row > 1, row + 13 + 1 < status_row], [1, 1])
    close
    call win_gotoid(game_win)
    let &lines = lines
    let &columns = columns
    call goda_rogue#do('redraw')
  endif
  call goda_rogue#do('map')
  let game = bufnr('%')
  enew
  call s:check('items closed elsewhere', s:item_lines(), [])
  execute 'buffer' game
  call s:check('items back', len(s:item_lines()) > 0, 1)
  call goda_rogue#do('items')
  call s:check('items closed', s:item_lines(), [])

  " The last messages: a window too, toggled (Shougo 2026-12-06).
  let status = s:status()
  call goda_rogue#do('messages')
  call s:check('messages cost no turn', s:status(), status)
  let msgs = s:floats('^ メッセージ $')
  call s:check('messages window', len(msgs), 1)
  call s:check('messages lines', len(get(msgs, 0, #{lines: []}).lines) > 0, 1)
  call goda_rogue#do('messages')
  call s:check('messages closed', len(s:floats('^ メッセージ $')), 0)

  " What the player sees: a window too, toggled (Shougo 2026-12-07).
  call goda_rogue#do('sights')
  call s:check('sights cost no turn', s:status(), status)
  let sights = s:floats('^ 見えるもの $')
  call s:check('sights window', len(sights), 1)
  call s:check('sights lines', len(get(sights, 0, #{lines: []}).lines) > 0, 1)
  call goda_rogue#do('sights')
  call s:check('sights closed', len(s:floats('^ 見えるもの $')), 0)

  " An error is printed, not thrown, and the screen stays.
  let before = getline(1, '$')
  call goda_rogue#do('fly')
  call s:check('unknown action', getline(1, '$'), before)
  call s:check('error message', execute('messages') =~# 'unknown action "fly"', 1)

  call s:items()

  " Elsewhere it does nothing.
  enew
  call goda_rogue#do('move', 'left')
  call s:check('other buffer', getline(1, '$'), [''])
endfunction

" The replay file: suspend, resume, save and watch.
function! s:replays() abort
  call goda_rogue#start(#{dungeon: 'cave', seed: 'replay1'})
  for dir in ['right', 'left', 'down', 'up']
    call goda_rogue#do('move', dir)
  endfor
  call goda_rogue#do('wait')
  let status = s:timeless(s:status())
  let file = goda_rogue#last_replay()
  call s:check('replay file', get(readfile(file), 0, ''), '# goda-rogue replay')

  call goda_rogue#do('suspend')
  call s:check('suspended', getline(2), '  冒険を中断した。')
  call goda_rogue#do('wait')
  call s:check('no game after suspending', execute('messages') =~# '冒険をしていない', 1)

  " Starting again offers to resume it.
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#start()
  call s:check('resume prompt', get(s:asked, 'title', '') =~# '^中断した冒険があります（はじまりの洞窟 1F', 1)
  call s:check('resume choices', get(s:asked, 'choices', []), ['再開する', '捨てて新しく始める'])
  call s:answer(1)
  unlet g:goda_rogue#prompt_func
  call s:check('resumed', s:messages()[-1], '冒険を再開した。')
  call s:check('resumed status', s:timeless(s:status()), status)

  let saved = goda_rogue#save_replay('e2e')
  call s:check('saved', fnamemodify(saved, ':t'), 'e2e.replay')
  call s:check('saved file', readfile(saved), readfile(file))

  " Watched: it plays by itself; paused and stepped to its end here.
  call goda_rogue#replay(saved)
  call goda_rogue#replay_pause()
  call s:check('watch', getline('$') =~# '^リプレイ  0/\d\+$', 1)
  call goda_rogue#replay_step(-1)
  call s:check('watched', getline('$') =~# '^リプレイ  \(\d\+\)/\1$', 1)
  call s:check('watched status', s:timeless(s:status(line('$') - 4)), status)
  call goda_rogue#do('wait')
  call s:check('no action while watching', execute('messages') =~# 'a replay or a bot is being watched', 1)

  " A bot plays, watched the same way; the suspended run stays. (A seed
  " whose runs end fast whatever the bot's own seed: on some floors a big
  " monster house makes the careful bot think for seconds a step, too
  " long under -race.)
  call goda_rogue#watch_bot(#{dungeon: 'cave', seed: 'bot2'})
  call goda_rogue#replay_pause()
  call s:check('bot', getline('$'), 'Bot（careful）  0 手')
  call s:check('bot floor', getline(1) =~# '^1F ', 1)
  call goda_rogue#replay_step(3)
  call s:check('bot stepped', getline('$'), 'Bot（careful）  3 手')
  call goda_rogue#replay_step(-1)
  call s:check('bot run over', search('^  結果 ', 'nw') > 0, 1)
  " Played by itself, and paused.
  call goda_rogue#set_option('replay_interval', 20)
  call goda_rogue#watch_bot(#{dungeon: 'cave', seed: 'bot2'})
  sleep 300m
  call s:check('watched by itself', matchstr(getline('$'), '\d\+\ze 手$') > 0, 1)
  call goda_rogue#replay_pause()
  " (A screen sent before the pause may come after it.)
  sleep 100m
  let paused = getline('$')
  sleep 200m
  call s:check('paused', getline('$'), paused)
  " At another speed: paused, it stays so, and plays again at that one.
  call s:check('speed', goda_rogue#replay_speed(60000), 60000)
  call s:check('twice as fast', goda_rogue#replay_speed('*2'), 30000)
  call s:check('half as fast', goda_rogue#replay_speed('/2'), 60000)
  call s:check('speed kept', goda_rogue#replay_speed('*1'), 60000)
  call s:check('the fastest', goda_rogue#replay_speed(0), 1)
  call s:check('no speed', goda_rogue#replay_speed('fast'), 1)
  call s:check('no speed said', execute('messages') =~# 'replay_speed: not milliseconds', 1)
  call goda_rogue#replay_speed(60000)
  sleep 100m
  call s:check('paused at another speed', getline('$'), paused)
  call goda_rogue#replay_pause()
  sleep 100m
  call s:check('slow', getline('$'), paused)
  " While it plays.
  call goda_rogue#replay_speed(20)
  sleep 300m
  call s:check('faster', getline('$') !=# paused, 1)
  call goda_rogue#replay_pause()
  sleep 100m
  call goda_rogue#set_option('replay_interval', 300)
  call s:check('bot left the replay', readfile(goda_rogue#last_replay()), readfile(saved))
  " The run of the bot, compared with what a bot would have done.
  call goda_rogue#compare_bot(goda_rogue#bot_replay())
  call s:check('compare buffer', bufname('%'), 'goda-rogue://compare')
  call s:check('compare title', getline(1) =~# '^リプレイと Bot（careful）の比較  はじまりの洞窟  シード bot2$', 1)
  call s:check('compare counts', getline(2) =~# '^判断 \d\+ 回のうち、', 1)
  call goda_rogue#compare_bot(goda_rogue#bot_replay(), 'reckless')
  call s:check('compare title of a style', getline(1) =~# 'Bot（reckless）', 1)

  " Its replay can be saved under a name, and the run of a bot before is
  " kept beside the next one.
  let botsaved = goda_rogue#save_replay('e2e-bot', goda_rogue#bot_replay())
  call s:check('bot replay saved', readfile(botsaved), readfile(goda_rogue#bot_replay()))
  let first = readfile(goda_rogue#bot_replay())
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#start()
  if get(s:asked, 'title', '') !~# '^ダンジョン'
    " (The run left behind: not resumed.)
    call s:answer(2)
  endif
  call s:answer(1)
  call s:answer(5)
  call s:answer(2)
  call s:check('bot menu', get(s:asked, 'title', ''), 'Bot')
  call s:check('bot menu choices', get(s:asked, 'choices', [])[-1:], ['戻る'])
  call s:answer(2)
  unlet g:goda_rogue#prompt_func
  call goda_rogue#replay_pause()
  call s:check('bot of the menu', getline('$'), 'Bot（reckless）  0 手')
  let kept = glob(g:goda_rogue#data_dir . '/replays/bot/*-cave*.replay', 1, 1)
  call s:check('kept bot replay', len(filter(kept, {_, f -> readfile(f) == first})), 1)
  call goda_rogue#watch_bot(#{dungeon: 'cave', seed: 'bot2'})
  call goda_rogue#replay_pause()
  call goda_rogue#replay_step(-1)
  " Its own replay is kept, and can be watched.
  call goda_rogue#replay(goda_rogue#bot_replay())
  call goda_rogue#replay_pause()
  call goda_rogue#replay_step(-1)
  call s:check('bot replay watched', getline('$') =~# '^リプレイ  \(\d\+\)/\1$', 1)
  call s:check('bot replay over', search('^  結果 ', 'nw') > 0, 1)

  " A new run keeps the replay of the one before, not over here.
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  call goda_rogue#start(#{dungeon: 'cave', seed: 'replay2'})
  call s:answer(2)
  unlet g:goda_rogue#prompt_func
  let auto = glob(g:goda_rogue#data_dir . '/replays/auto/*-cave*.replay', 1, 1)
  call s:check('kept replay', len(filter(auto, {_, f -> readfile(f) == readfile(saved)})), 1)

  " Played on from another run (the saved one) at a turn, and handed over
  " to a bot and taken back.
  call goda_rogue#suspend()
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#continue(saved, 2)
  call s:check('continue asks', get(s:asked, 'choices', []), ['捨てて続きを遊ぶ', 'やめる'])
  call s:answer(1)
  unlet g:goda_rogue#prompt_func
  call s:check('continued', s:messages()[-1], '冒険の続きを始めた（1F、2ターン）。')
  " The same from the menu, by the path of the file as the user writes it.
  call goda_rogue#suspend()
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#start()
  call s:answer(2)
  call s:answer(index(s:asked.choices, 'リプレイの続きを遊ぶ') + 1)
  call s:check('replays', len(filter(copy(s:asked.choices), {_, c -> c =~# '^e2e（はじまりの洞窟  '})), 1)
  call s:answer(index(s:asked.choices, 'ファイルのパスを入力する') + 1)
  call s:check('replay path', [s:asked.input, s:asked.file], [v:true, v:true])
  let $GODA_ROGUE_SHARED = fnamemodify(saved, ':h')
  call s:answer('$GODA_ROGUE_SHARED/e2e.replay')
  call s:check('replay turn', s:asked.title =~# '^はじまりの洞窟 \d\+F：続きのターン数（1〜\d\+、空なら最後から）$', 1)
  call s:answer('2')
  unlet g:goda_rogue#prompt_func
  call s:check('continued from the menu', s:messages()[-1], '冒険の続きを始めた（1F、2ターン）。')
  call goda_rogue#bot_play()
  call s:check('bot plays', getline('$'), 'Bot（慎重）が遊んでいる  0 手')
  call goda_rogue#bot_play()
  call s:check('bot gave back', s:messages()[-1], 'Bot から交代した。')
  " It plays by itself (the clock of the Go side), and stops when taken
  " back.
  let g:goda_rogue#replay_interval = 20
  call goda_rogue#bot_play()
  sleep 400m
  call s:check('bot played by itself', matchstr(getline('$'), '\d\+\ze 手$') > 0, 1)
  call goda_rogue#bot_play()
  let after = getline(1, '$')
  sleep 200m
  call s:check('bot stopped', getline(1, '$'), after)
  unlet g:goda_rogue#replay_interval
  call goda_rogue#bot_play('reckless')
  call goda_rogue#do('wait')
  call s:check('a key takes it back', getline('$') !~# '^Bot（', 1)
  let marks = filter(readfile(goda_rogue#last_replay()), {_, l -> l =~# '\t\(bot\|human\)'})
  call s:check('marks', map(marks, {_, l -> substitute(l, '^\d\+\t', '', '')}),
        \ ["bot\tcareful", 'human', "bot\tcareful", 'human', "bot\treckless", 'human'])
endfunction

" The debug mode: off by default, on with g:goda_rogue#debug.
function! s:debug() abort
  " (No suspended run to offer to resume.)
  call delete(goda_rogue#last_replay())
  call goda_rogue#start(#{dungeon: 'cave', seed: 'debug'})
  call goda_rogue#do('debug', 'gold')
  call s:check('debug disabled', execute('messages') =~# 'debug: not enabled', 1)

  let g:goda_rogue#debug = 1
  call goda_rogue#start(#{dungeon: 'cave', seed: 'debug'})
  call goda_rogue#do('debug', 'floor', '4')
  call s:check('debug floor', getline(1) =~# '^4F ', 1)
  call s:check('debug status', s:status() =~# '  デバッグ$', 1)
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#do('debug')
  call s:check('debug menu', get(s:asked, 'title', ''), 'デバッグ')
  call s:answer(index(s:asked.choices, '1000G 得る') + 1)
  call s:check('debug gold', getline(1) =~# '1000G$', 1)

  " Several items put in a pot at once: the prompt takes a list.
  call goda_rogue#do('debug', 'item', 'hozon')
  call goda_rogue#do('debug', 'item', 'yakusou')
  call goda_rogue#do('debug', 'item', 'otogiri')
  " (Unidentified: known by their icons.)
  call goda_rogue#do('inventory')
  call s:answer(match(s:asked.choices, '^壺') + 1)
  call s:answer(index(s:asked.choices, '入れる') + 1)
  call s:check('put in many', get(s:asked, 'multi', v:false), v:true)
  let grasses = filter(range(1, len(s:asked.choices)), {_, i -> s:asked.choices[i - 1] =~# '^草'})
  call s:check('grasses', len(grasses), 2)
  call s:answer(grasses)
  call goda_rogue#do('inventory')
  call s:check('put in', filter(copy(s:asked.choices), {_, c -> c =~# '^草\|^壺'}),
        \ filter(copy(s:asked.choices), {_, c -> c =~# '^壺.*【草草】$'}))
  call goda_rogue#do('cancel')

  " Naming a kind not identified: a text prompt, then the name shows.
  call goda_rogue#do('debug', 'item', 'konran')
  call goda_rogue#do('inventory')
  " (The newest item, the last of its kind: a grass not yet in a pot.)
  call s:answer(match(s:asked.choices, '^草') + 1)
  call s:answer(index(s:asked.choices, '名前をつける') + 1)
  call s:check('name prompt', get(s:asked, 'input', v:false), v:true)
  call s:answer('混乱?')
  call goda_rogue#do('inventory')
  call s:check('named', len(filter(copy(s:asked.choices), {_, c -> c =~# '「混乱?」'})), 1)
  call goda_rogue#do('cancel')

  " The window of the items stays over the map in a game window made
  " smaller (a memo opened under it, issue #4): what does not fit ends in
  " "…".
  for id in ['yakusou', 'otogiri', 'dokusou', 'shikibetsu', 'kaifukutsubo',
        \ 'donsoku', 'kanashibari', 'zowazowa', 'powerup', 'kaensou', 'akari']
    call goda_rogue#do('debug', 'item', id)
  endfor
  if empty(s:item_lines())
    call goda_rogue#do('items')
  endif
  let game = win_getid()
  " (The game window left about 12 lines high: 5 for the window.)
  execute 'botright' (winheight(0) - 13) 'new'
  let other = win_getid()
  call win_gotoid(game)
  call goda_rogue#do('redraw')
  let room = winheight(0) - 1 - 4 - 2
  let lines = s:item_lines()
  call s:check('items fit', [room > 0, len(lines) <= room, get(lines, -1, '')], [1, 1, '…'])
  call win_execute(other, 'close')
  call goda_rogue#do('redraw')
  call s:check('items all', len(s:item_lines()) > room, 1)
  call goda_rogue#do('items')

  " A state file: the scene written, and a run started from it.
  let path = goda_rogue#dump_state('e2e')
  call s:check('state written', filereadable(path), 1)
  call s:check('state floor', index(readfile(path), "階\t4") >= 0, 1)
  call goda_rogue#load_state('e2e')
  call s:check('state loaded', getline(1) =~# '^4F ', 1)
  call s:check('state status', s:status() =~# '  デバッグ$', 1)
  call s:put_in_menu()
  if has('nvim')
    call s:menu_cursor()
  endif
  unlet g:goda_rogue#prompt_func
  unlet g:goda_rogue#debug
endfunction

" The records of the finished runs.
function! s:records() abort
  " A run that ends: waiting, until a monster, hunger or the wind ends it.
  call delete(goda_rogue#last_replay())
  call goda_rogue#start(#{dungeon: 'cave', seed: 'records'})
  for _ in range(3000)
    if search('冒険の結果', 'nw') > 0
      break
    endif
    call goda_rogue#do('wait')
  endfor
  call s:check('a run over', search('冒険の結果', 'nw') > 0, 1)

  " Over, a key asks what comes next: the same dungeon again.
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#do('wait')
  call s:check('over prompt', get(s:asked, 'title', '') =~# '^冒険は終わった（', 1)
  call s:check('over choices', get(s:asked, 'choices', []),
        \ ['同じダンジョンに再挑戦する', 'この階を Bot でやりなおす', '同じシードでもう一度', 'ダンジョンを選ぶ', '結果を見る'])
  call s:answer(5)
  call s:check('the result stays', search('冒険の結果', 'nw') > 0, 1)
  " Its picture moves (but in Vim, in Ex mode here, as the book of the
  " monsters below), and is still again without the option.
  call goda_rogue#set_option('effects', v:true)
  call goda_rogue#do('redraw')
  let [shown, wait] = [getline(1, '$'), 0]
  while getline(1, '$') ==# shown && wait < (has('nvim') ? 100 : 10)
    sleep 50m
    let wait += 1
  endwhile
  call s:check('result moves', getline(1, '$') !=# shown, has('nvim'))
  call goda_rogue#set_option('effects', v:false)
  call goda_rogue#do('redraw')
  let shown = getline(1, '$')
  sleep 300m
  call s:check('result still', getline(1, '$') ==# shown, 1)
  call goda_rogue#set_option('effects', has('nvim'))
  call goda_rogue#do('wait')
  call s:answer(1)
  call s:check('retried', getline(1) =~# '^1F ', 1)
  call s:check('retried: a new run', search('冒険の結果', 'nw'), 0)
  " (The first message: a new seed may have something happen on arriving,
  " as 何かが光った！)
  call s:check('retried: the same dungeon', get(s:messages(), 0, ''), '1F に着いた。')
  call s:check('retried: another seed', s:status() =~# 'シード records$', 0)

  " The same seed again: the same floors. (The debug mode ends the run.)
  " (Its challenge and the number of it stay too.)
  call goda_rogue#start(#{dungeon: 'cave', seed: 'again', challenge: 'lowhp', challenge_number: 77})
  let first = getline(2, line('$') - 5)
  for _ in range(3000)
    if search('冒険の結果', 'nw') > 0
      break
    endif
    call goda_rogue#do('wait')
  endfor
  call goda_rogue#do('wait')
  call s:answer(3)
  call s:check('again: the same seed', s:status() =~# 'シード again$', 1)
  call s:check('again: the same floor', getline(2, line('$') - 5), first)
  call s:check('again: the same challenge', join(s:messages()) =~# '縛り：最大HP 77 以下', 1)
  " The floor lost played again, from the arrival there (by the player
  " here: a bot plays on by itself).
  for _ in range(3000)
    if search('冒険の結果', 'nw') > 0
      break
    endif
    call goda_rogue#do('wait')
  endfor
  call goda_rogue#retry_floor('human')
  call s:check('retry floor', join(s:messages()) =~# 'F をやりなおす（', 1)
  call s:check('retry floor: no result', search('冒険の結果', 'nw'), 0)
  unlet g:goda_rogue#prompt_func
  call goda_rogue#records()
  call s:check('records buffer', bufname('%'), 'goda-rogue://records')
  call s:check('records buffer options', [&buftype, &modifiable, &filetype], ['nofile', 0, 'goda-rogue-records'])
  call s:check('records', getline(1), '自己ベスト')
  call s:check('all records', search('^すべての記録（\d\+回', 'n') > 0, 1)
  call goda_rogue#set_option('effects', v:true)
  call goda_rogue#zukan()
  " Its pictures move, those in sight.  (Vim is in Ex mode here, as if a
  " command were typed: they wait.)
  let [shown, wait] = [getline(1, '$'), 0]
  while getline(1, '$') ==# shown && wait < (has('nvim') ? 100 : 10)
    sleep 50m
    let wait += 1
  endwhile
  call s:check('zukan moves', getline(1, '$') !=# shown, has('nvim'))
  call goda_rogue#set_option('effects', has('nvim'))
  call s:check('zukan buffer', [bufname('%'), &buftype, &modifiable, &filetype],
        \ ['goda-rogue://zukan', 'nofile', 0, 'goda-rogue-zukan'])
  call s:check('zukan', [getline(1) =~# '^モンスター図鑑（', search('龍帝  ランク4', 'n') > 0], [1, 1])
  call s:check('zukan of the run', search('F での数値', 'n') > 0, 1)
  " (Opened again over itself, it still goes back to the one before.)
  call goda_rogue#zukan()
  call feedkeys('q', 'x')
  call s:check('zukan q', bufname('%'), 'goda-rogue://records')
  call goda_rogue#zukan()
  call feedkeys("\<Esc>", 'x')
  call s:check('zukan <Esc>', bufname('%'), 'goda-rogue://records')
endfunction

" A run that this version cannot resume: a short reason in Japanese, the
" error in the messages (the long English error cut the prompt off).
function! s:broken() abort
  call goda_rogue#suspend()
  call writefile(['# goda-rogue replay', 'format	2', 'dungeon	cave',
        \ 'hash	00000000', 'seed	broken', '---'], goda_rogue#last_replay())
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let s:asked = {}
  call goda_rogue#start()
  call s:check('broken prompt', get(s:asked, 'title', ''),
        \ '再開できない冒険があります（はじまりの洞窟：ゲームが更新された）')
  call s:check('broken error', execute('messages') =~# 'has changed', 1)
  unlet g:goda_rogue#prompt_func
endfunction

" A monster looked up comes with its picture, in a window over the map: gone
" with the next action.  It is in color (its groups defined), or in braille
" where half blocks are two cells wide, none there without the option braille.
function! s:picture() abort
  let g:goda_rogue#prompt_func = function('s:fake_prompt')
  let Lines = {-> filter(s:floats(''), {_, f -> join(f.lines) =~# '[⠁-⣿▀▄]'})}
  for [width, braille, shown] in [['single', v:true, 1], ['single', v:false, 1],
        \ ['double', v:true, 1], ['double', v:false, 0]]
    let &ambiwidth = width
    call goda_rogue#set_option('braille', braille)
    let s:asked = {}
    call goda_rogue#start(#{dungeon: 'cave', seed: 'e2e'})
    if !empty(s:asked)
      " (A run left behind: not resumed.)
      call s:answer(2)
    endif
    call goda_rogue#do('monsters')
    call s:check('no picture of the list', Lines(), [])
    call s:answer(match(s:asked.choices, '^鼠') + 1)
    call s:check('picture ' . width . braille, len(Lines()), shown)
    if shown
      call s:check('picture color ' . width, join(Lines()[0].lines) =~# '[▀▄]', width ==# 'single')
      call s:check('picture groups ' . width, len(filter(getcompletion('GodaRogueBlock', 'highlight'),
            \ {_, g -> g =~# '5c3a1c' && synIDattr(hlID(g), 'fg#', 'gui') . synIDattr(hlID(g), 'bg#', 'gui') =~# '5c3a1c'})) > 0, 1)
      call s:check('picture tiles', Lines()[0].tiles, 1)
    endif
    call s:answer(0)
    call s:check('picture closed ' . width . braille, Lines(), [])
  endfor
  set ambiwidth=single
  call goda_rogue#set_option('braille', v:true)
  unlet g:goda_rogue#prompt_func
endfunction

" What to do next, asked after a run a monster ended, is under the picture of
" the monster, in a low window too (the popup of Vim).
function! s:under_picture() abort
  if has('nvim')
    return
  endif
  let size = [&lines, &columns]
  set lines=34 columns=100
  let file = tempname()
  call writefile(['ダンジョン	cave', '階	1', '主人公	3,2', 'HP	1/50',
        \ '敵	4,2 nezumi4', '地形', '########', '#......#', '#......#',
        \ '#......>', '########'], file)
  call goda_rogue#load_state(file)
  let end = 0
  for _ in range(50)
    call goda_rogue#do('wait')
    let end = search('[▀▄]', 'cnw') > 0 && search('冒険の結果', 'cnw') > 0
    if end
      break
    endif
  endfor
  call s:check('picture of the result', end, 1)
  call goda_rogue#do('wait')
  let popups = popup_list()
  call s:check('asked after the run', len(popups), 1)
  " (The picture is 12 lines high at most, from the title on.)
  let last = search('冒険の結果', 'cnw') + 10
  call s:check('under the picture',
        \ popup_getpos(popups[0]).line > screenpos(win_getid(), last, 1).row, 1)
  call goda_rogue#do('redraw')
  call popup_clear()
  let [&lines, &columns] = size
endfunction

" The status line {status} without its play time.
function! s:timeless(status) abort
  return substitute(a:status, '時間 \S\+', '', '')
endfunction

" English (g:goda_rogue#language): the messages and the screen; the
" names stay Japanese.
function! s:english() abort
  let g:goda_rogue#language = 'en'
  try
    let g:goda_rogue#prompt_func = function('s:fake_prompt')
    let s:asked = {}
    call goda_rogue#start(#{dungeon: 'cave', seed: 'e2e'})
    if !empty(s:asked)
      " (A run left behind: not resumed.)
      call s:answer(2)
    endif
    unlet g:goda_rogue#prompt_func
    call s:check('english message', get(s:messages(), 0, ''), 'You arrived at 1F.')
    call s:check('english status', s:status() =~# '^Atk \d\+ (no weapon)  Def \d\+ (no shield)', 1)
    " (Nothing carried at the start.)
    call goda_rogue#do('inventory')
    call s:check('english inventory', s:messages()[-1], 'You carry nothing.')
  finally
    unlet g:goda_rogue#language
  endtry
endfunction

try
  call s:start()
  call s:options()
  call s:actions()
  call s:records()
  call s:replays()
  call s:debug()
  call s:broken()
  call s:picture()
  call s:under_picture()
  call s:english()
catch
  call add(s:errors, v:throwpoint . ': ' . v:exception)
endtry
" On a failure, the messages too: an error the plugin printed (a request
" that failed) explains a check that failed after it.
call writefile(s:errors + (empty(s:errors) ? ['ok']
      \ : ['--- messages:'] + split(execute('messages'), "\n"))
      \ + goda#log(), s:result)
call goda#stop()
qall!
