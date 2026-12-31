" What is on the screen of a Vim (not in its buffer), a Vim in the terminal of
" this one, looked at from here: while a bot is watched with no key typed, and
" with the menus of an item.
" Failures go to $GODA_ROGUE_RESULT; it says "ok" at the end.

set nocompatible
set encoding=utf-8
let s:errors = []

if $GODA_ROGUE_INNER !=# ''
  " The Vim looked at.
  execute 'set runtimepath^=' . fnameescape($GODA_VIM_DIR)
  execute 'set runtimepath^=' . fnameescape($GODA_ROGUE_DIR)
  let g:goda_rogue#binary = $GODA_ROGUE_BINARY
  let g:goda_rogue#data_dir = tempname()
  call goda_rogue#set_option(#{replay_interval: 50, language: 'ja'})
  if $GODA_ROGUE_INNER =~# '^menu'
    set ttimeout ttimeoutlen=20
    let s:state = tempname()
    call writefile(["ダンジョン\tcave", "階\t2", "主人公\t2,2", "レベル\t5", "持ち物\tgousei 識別"]
          \ + ($GODA_ROGUE_INNER ==# 'menu-long' ? repeat(["持ち物\tkatana 識別"], 18) : [])
          \ + ['地形', '######', '#....#', '#....#', '######'], s:state)
    nnoremap i <Cmd>call goda_rogue#do('inventory')<CR>
    autocmd VimEnter * call goda_rogue#load_state(s:state)
    finish
  endif
  autocmd VimEnter * call goda_rogue#watch_bot(#{dungeon: 'cave', seed: 'bot2'})
        \ | call goda_rogue#do('items')
  finish
endif

let s:buf = 0

" Start the Vim looked at, for {what}, on a screen of {rows} and {cols}.
function! s:start(what, rows, cols) abort
  let s:rows = a:rows
  let s:buf = term_start([v:progpath, '-N', '-u', 'NONE', '-i', 'NONE', '-n',
        \ '-S', s:script],
        \ #{env: #{GODA_ROGUE_INNER: a:what, TERM: 'xterm-256color'},
        \   term_rows: a:rows, term_cols: a:cols})
endfunction
let s:script = expand('<sfile>:p')

" The text of the terminal.
function! s:text() abort
  call term_wait(s:buf, 20)
  return join(map(range(1, s:rows), {_, l -> term_getline(s:buf, l)}), "\n")
endfunction

" Wait until {F} is true of the text of the terminal, 20 s at most.
function! s:wait_for(name, F) abort
  let start = reltime()
  while reltimefloat(reltime(start)) < 20
    if a:F(s:text())
      return
    endif
    sleep 50m
  endwhile
  call add(s:errors, a:name . ":\n" . s:text())
endfunction

function! s:actions(text) abort
  return str2nr(matchstr(a:text, '\d\+\ze 手'))
endfunction

if has('terminal') && !has('win32')
  try
    call s:start('bot', 30, 100)
    call s:wait_for('the bot shows', {t -> t =~# '\d\+ 手'})
    call s:wait_for('the bot goes on', {t -> s:actions(t) >= 20})
    " The items picked up on the way, in their window.
    call s:wait_for('the items follow', {t -> t =~# '持ち物 [1-9]\d*/20 ═'})
    call job_stop(term_getjob(s:buf), 'kill')

    " The description of a pot, longer than a wide screen: folded, its end
    " shown.
    call s:start('menu', 55, 212)
    call s:wait_for('the state', {t -> t =~# '状態を読み込んだ'})
    call term_sendkeys(s:buf, 'i')
    call s:wait_for('the inventory', {t -> t =~# '║ 壺   合成の壺'})
    call term_sendkeys(s:buf, "\<CR>")
    call s:wait_for('the menu of the pot', {t -> t =~# '║ 説明 '})
    call term_sendkeys(s:buf, "jjjj\<CR>")
    call s:wait_for('the description, whole', {t -> t =~# '║ 割れると'
          \ && substitute(t, '[^ぁ-ん。]', '', 'g') =~# 'してかられる。'})
    " Closed, nothing of it is left beside the menu it came from (its border
    " was, on both sides).
    call term_sendkeys(s:buf, "\<Esc>")
    call s:wait_for('the menu again', {t -> t =~# '║ 見る ' && t !~# '割れると'})
    if s:text() =~# '║═\|═║\|╝═\|═╚'
      call add(s:errors, "left beside the menu:\n" . s:text())
    endif
    call job_stop(term_getjob(s:buf), 'kill')

    " On a small screen, a list too high for the map covers the half of a wide
    " character of the text under it, 次まで 19: over the other half, which Vim
    " leaves without the background, a popup of a no-break space.
    call s:start('menu-long', 20, 81)
    call s:wait_for('the state of many items', {t -> t =~# '状態を読み込んだ'})
    call term_sendkeys(s:buf, 'i')
    call s:wait_for('the edge of the long inventory', {t -> t =~# '║\%u00a0で 19'})
    if count(s:text(), "\u00a0") != 1
      call add(s:errors, "more than the half character hidden:\n" . s:text())
    endif
    call job_stop(term_getjob(s:buf), 'kill')
  catch
    call add(s:errors, v:throwpoint . ': ' . v:exception)
  endtry
endif
call writefile(empty(s:errors) ? ['ok'] : s:errors, $GODA_ROGUE_RESULT)
qall!
