" The mappings of the examples of README.md and of the help, as a user copies
" them. Failures go to $GODA_ROGUE_RESULT; it says "ok" at the end.

set nocompatible
set encoding=utf-8
let s:errors = []

" The keys mapped in a game buffer by the example of {file}.
function! s:keys(file) abort
  let lines = readfile($GODA_ROGUE_DIR . '/' . a:file)
  let first = match(lines, '^\s*autocmd FileType goda-rogue ')
  let last = match(lines, '^\s*endfunction$', first)
  let example = tempname()
  call writefile(lines[first : last], example)
  autocmd! FileType goda-rogue
  execute 'source' fnameescape(example)
  new
  setfiletype goda-rogue
  let maps = filter(maplist(), {_, m -> m.buffer && get(m, 'rhs', '') =~# 'goda_rogue#'})
  bwipeout!
  for m in maps
    if !m.nowait
      call add(s:errors, a:file . ': no <nowait>: ' . m.lhs)
    endif
  endfor
  return sort(map(maps, {_, m -> m.lhs}))
endfunction

try
  let s:readme = s:keys('README.md')
  let s:help = s:keys('doc/goda_rogue.txt')
  if index(s:readme, '<Space>') < 0 || s:readme !=# s:help
    call add(s:errors, 'keys: ' . string(s:readme) . ' and ' . string(s:help))
  endif
catch
  call add(s:errors, v:throwpoint . ': ' . v:exception)
endtry
call writefile(empty(s:errors) ? ['ok'] : s:errors, $GODA_ROGUE_RESULT)
qall!
