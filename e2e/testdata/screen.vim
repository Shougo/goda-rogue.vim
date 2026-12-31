" What is on the screen of a Vim (not in its buffer) while a bot is watched
" with no key typed: a Vim in the terminal of this one, looked at from here.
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
  autocmd VimEnter * call goda_rogue#watch_bot(#{dungeon: 'cave', seed: 'bot2'})
        \ | call goda_rogue#do('items')
  finish
endif

let s:buf = 0

" The text of the terminal.
function! s:text() abort
  call term_wait(s:buf, 20)
  return join(map(range(1, 30), {_, l -> term_getline(s:buf, l)}), "\n")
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
    let s:buf = term_start([v:progpath, '-N', '-u', 'NONE', '-i', 'NONE', '-n',
          \ '-S', expand('<sfile>:p')],
          \ #{env: #{GODA_ROGUE_INNER: '1', TERM: 'xterm-256color'}, term_rows: 30, term_cols: 100})
    call s:wait_for('the bot shows', {t -> t =~# '\d\+ 手'})
    call s:wait_for('the bot goes on', {t -> s:actions(t) >= 20})
    " The items picked up on the way, in their window.
    call s:wait_for('the items follow', {t -> t =~# '持ち物 [1-9]\d*/20 ═'})
    call job_stop(term_getjob(s:buf), 'kill')
  catch
    call add(s:errors, v:throwpoint . ': ' . v:exception)
  endtry
endif
call writefile(empty(s:errors) ? ['ok'] : s:errors, $GODA_ROGUE_RESULT)
qall!
