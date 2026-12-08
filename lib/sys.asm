; sys.asm  Contains file IO functions
;  Register Windows ABI           JKV ABI
;  0  rax   Return value
;  1  rcx   First argument
;  2  rdx   Second argument
;  3  rbx   Preserved             Size of arguments on stack (bytes)
;  4  rsp   Stack pointer
;  5  rbp   Preserved
;  6  rsi   Preserved
;  7  rdi   Preserved             Function called for syscall
;  8  r8    Third argument
;  9  r9    Forth argument
;  10 r10   Used in syscall
;  11 r11   Used in syscall
;  12 r12   Preserved
;  13 r13   Preserved
;  14 r14   Preserved
;  15 r15   Preserved              Error pointer. 0 (nil) means ok.

%define STD_INPUT_HANDLE  -10
%define STD_OUTPUT_HANDLE -11
%define STD_ERROR_HANDLE  -12

extern GetStdHandle
extern GetProcessHeap
extern ExitProcess
extern HeapAlloc
extern HeapFree
extern printf
extern fflush
extern QueryPerformanceCounter
extern QueryPerformanceFrequency
extern Sleep
extern LoadLibraryA
extern GetProcAddress

; Global variables
global argc, argv, args, env, envs, envc
global allocation_count
global f32sign_mask
global f64sign_mask
global processHeap
global tick_frequency

; Global functions
global _sysinit
global _exit
global _cstrlen
global _lptr
global _cptr
global _len
global _set_len
global _bitlen
global _alloc
global _free_struct
global _free_slice
global _free_string
global _print
global _low_byte
global _floor
global _ceil
global _mul64
global _int32
global _int64
global _uint64
global _invert_err
global _syscall
global _get_ticks
global _get_tick_freq
global time_used_str
global alloc_size_str
global _get_proc_address
global _load_library

;-------------
section .rodata
;-------------
alignb 8
crlf_str               db 0Dh, 0Ah, 00h
default_assert_mess    db "Assert failed", 00h

alignb 8
alloc_size_str  dq 76
                db `--------------------------------------\nLeaked memory: %d   Error code: %d\n`, 00h
alignb 8
time_used_str   dq 14
                db `Time used: %d.%03d mS`,0Ah,  00h

;-------------
section .bss
;-------------
alignb 8
stdOutputHandle resq 1
stdErrorHandle  resq 1
stdInputHandle  resq 1
processHeap     resq 1

;-------------
section .data
;-------------
f64sign_mask: dq 0x8000_0000_0000_0000
f32sign_mask: dq 0x8_000_0000
argc: dq 0
argv: dq 0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0
args: dq 0   ; Slice for arguments
envs: dq 0   ; Slice for environment
env: dq 0
envc: dq 0
allocation_count   dq 0
tick_count: dq 0
start_ticks: dq 0
tick_frequency: dq 0

;-------------
section .text
;-------------

; tick will read the performace counter and return a signed 64 bit integer in rax
_get_ticks:
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    and rsp, -16                     ; Align stack by clearing the 4 lsb
    sub rsp, 32                      ; Reserve shadow space
    mov rcx, tick_count              ; Argument 1, points to where tick count should be saved
    call QueryPerformanceCounter
    mov rax, [tick_count]
    sub rax, [start_ticks]
    leave                            ; Epilogue: Restore old frame pointer
    ret                              ; Epilogue: Return

_get_tick_freq:
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    and rsp, -16                     ; Align stack by clearing the 4 lsb
    sub rsp, 32                      ; Reserve shadow space
    mov rcx, tick_frequency              ; Argument 1, points to where tick count should be saved
    call QueryPerformanceFrequency
    leave                            ; Epilogue: Restore old frame pointer
    ret                              ; Epilogue: Return

_low_byte:
    xor rax, rax
    mov al, byte [rsp+8]
    mov [rsp+16], rax
    ret

_print:
    pop r12
    mov rdi, printf
    call _syscall
    mov rdi, printf
    mov rax, crlf_str
    mov [rsp], rax
    mov rbx, 16
    call _syscall
    call _flush
    push r12
    ret

; _printf is the local version of printf from msvcrt.dll
; All parameters are pushed on the stack. [rsp] is the format string
; All strings must be C-strings.
; Stack size should be in rbx, 8 bytes for each parameter in the format string
; Note that the format string has 8 bytes initial length/capacity
global _printf
_printf:
    pop r12
    mov rdi, printf
    call _syscall
    push r12
    ret

global _fflush
global _flush
_fflush:
_flush:
    push rbp              ; Save old frame pointer
    mov rbp, rsp          ; Setup new frame pointer
    and rsp, -16          ; Align stack by clearing the 4 lsb
    sub rsp, 96           ; Reserve space for arguments to the called function
    xor rcx, rcx          ; Clear arg 1 in order to flush all streams
    call fflush
    leave
    ret

; alloc returns a pointerto the allocated memory in rax.
; One argument is needed, in rax, and that is the requested size in bytes.
; Returns the pointer in rax
_alloc:
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    and rsp, -16                     ; Align stack by clearing the 4 lsb
    sub rsp, 32                      ; Reserve shadow space
    add [allocation_count], rax      ; Increment total allocated count
    mov rcx, [processHeap]           ; Argument 1, Handle from GetProcessHeap moved into rcx
    mov rdx, 8                       ; Arbument 2, Flags into rdx, 8 means allocated memory is zeroed
    mov r8, rax                      ; Argument 3, size requested
    add r8, 8
    call HeapAlloc
    leave                            ; Epilogue: Restore old frame pointer
    ret                              ; Epilogue: Return

; _free_struct will free memory with the given size..L1
; size is actualy only used to decrement allocation_count.
; rax is pointer to heap
; rcx is size
_free_struct:
    push rbp
    mov rbp, rsp
    and rsp, -16                     ; Align stack by clearing the 4 lsb
    sub rsp, 40                      ; Reserve shadow space
    mov rdi, rax                     ; Save objecgt pointer in rdi

    sub [allocation_count], rcx,     ; Decrement allocated count

    mov rcx, [processHeap]           ; Argument 1, Handle from GetProcessHeap moved into rcx
    mov rdx, 0                       ; Argument 2, flags into rdx, 0 must be used
    mov r8, rdi                      ; Argument 3, move memory pointer into r8
    call HeapFree                    ; Do the actual freeing of the memory
    or rax, rax                      ; Check that Free returned 1
    jnz .L2
    mov r15, 103
.L2:
    leave
    ret

; _free_slice will free memory used by the slice
; rax is pointer to the slice on the heap (points to len/cap)
; rcx is element size in bytes
_free_slice:
    push rbp
    mov rbp, rsp
    and rsp, -16                     ; Align stack by clearing the 4 lsb
    sub rsp, 40                      ; Reserve shadow space

    or rax, rax                      ; Check for nil
    jz .L2

    mov rdi, rax                     ; Save objecgt pointer in rdi
    mov rax, [rdi]                   ; Load len/cap
    shr rax, 32                      ; Extract cap
    imul rax, rcx                    ; Multiply capacity by elementsize
    add rax, 8                       ; Add space for len/cap
    mov rcx, rax
    sub [allocation_count], rcx,     ; Decrement allocated count

    mov rcx, [processHeap]           ; Argument 1, Handle from GetProcessHeap moved into rcx
    mov rdx, 0                       ; Argument 2, flags into rdx, 0 must be used
    mov r8, rdi                      ; Argument 3, move memory pointer into r8
    call HeapFree                    ; Do the actual freeing of the memory
    or rax, rax                      ; Check that Free returned 1
    jnz .L2
    mov r15, 103
.L2:
    leave
    ret

; _free_string will free the string pointed to by rax, assuming it is a string with len/cap.
; It assumes it is from the default Process Heap returned from GetProcessHeap
; No return value. Will set r15 on error.
_free_string:
    push rbp
    mov rbp, rsp
    ; Check for nil
    or rax, rax
    jz .L1
    ; Check for zero cap
    mov rcx, [rax]
    shr rcx, 32
    or rcx, rcx
    jz .L1

    and rsp, -16                     ; Align stack by clearing the 4 lsb
    sub rsp, 40                      ; Reserve shadow space

    mov rcx, [rax]                   ; Load len/cap qword
    shr rcx, 32                      ; Extract capacity in the high 32bits
    add rcx, 8
    jz .L1                           ; Do not free if cap is zero
    sub [allocation_count], rcx      ; Decrement allocated count
    push rax                    ; Save object pointer

    mov rcx, [processHeap]           ; Argument 1, Handle from GetProcessHeap moved into rcx
    mov rdx, 0                       ; Argument 2, flags into rdx, 0 must be used
    pop r8
    call HeapFree                    ; Do the actual freeing of the memory
    or rax, rax                      ; Check that Free returned 1
    jnz .L1
    mov r15, 102

.L1:
    leave
    ret

_cptr:
    mov rax, [rsp+8]
    add rax, 8
    mov [rsp+16], rax
    ret

_lptr:
    mov rax, [rsp+8]
    mov [rsp+16], rax
    ret

_len:
    mov rax, [rsp+8]
    or rax, rax
    jz .L1
    mov rax, [rax]
    and rax, 0x7FFFFFFF
    mov [rsp+16], rax
.L1:
    ret

_set_len:
    mov rax, [rsp+8]
    or rax, rax
    jz .L1
    mov rbx, [rsp+16]
    mov dword [rax], ebx
.L1:
    ret

_bitlen:
    mov rcx, [rsp+8]
    bsr rax, rcx
    jnz  .L1
    mov rax, -1
.L1:
    inc rax
    mov [rsp+16], rax
    ret

_floor:
    mov rax, [rsp+8]
    movq xmm0, rax
    roundsd xmm0, xmm0, 1
    movq rax, xmm0
    mov [rsp+16], rax
    ret

_ceil:
    mov rax, [rsp+8]
    movq xmm0, rax
    roundsd xmm0, xmm0, 2
    movq rax, xmm0
    mov [rsp+16], rax
    ret

_mul64:
    mov rax, [rsp+8]    ; Load the first operand into RAX
    mov rsi, [rsp+16]   ; Lo the second operand into si
    mul rsi             ; Multiply unsigned RAX by RSI. Now rdx is upper, rax is lower 64 bits
    mov [rsp+24], rdx
    mov [rsp+32], rax
    ret

_int64:
    mov rax, [rsp+8]
    movq xmm0, rax
    cvtsd2si rax, xmm0
    mov [rsp+16], rax
    ret

; uint64 will convert from a 64 bit float to a 64 bit signed integer.
; NB: Will not convert correctly for values >= 0x8000000000000000
_uint64:
    mov rax, [rsp+8]
    movq xmm0, rax
    cvtsd2si rax, xmm0
    mov [rsp+16], rax
    ret

_int32:
    mov rax, [rsp+8]
    movq xmm0, rax
    cvttss2si  rax, xmm0
    mov [rsp+16], rax
    ret

_load_library:
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    and rsp, -16                     ; Prologue: Align stack by clearing the 4 lsb
    sub rsp, 48                      ; Prologue: Reserve shadow space
    mov rcx, [rbp+16]
    add rcx,  8
    call LoadLibraryA
    mov [rbp+24], rax
    leave
    ret

_get_proc_address:
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    and rsp, -16                     ; Prologue: Align stack by clearing the 4 lsb
    sub rsp, 48                      ; Prologue: Reserve shadow space

    mov rcx, [rbp+16]                ; Parameter 1 is handle to dll
    mov rdx, [rbp+24]                ; Parameter 2 is zero-terminated name of function
    add rdx, 8
    call GetProcAddress
    mov [rbp+32], rax
    leave
    ret

_sysinit:
    ; sysinit will initialize the console handles
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    and rsp, -16                     ; Prologue: Align stack by clearing the 4 lsb
    sub rsp, 48                      ; Prologue: Reserve shadow space

    ; Copy argc/argv pointers to global variables
    mov [argc],rcx
    mov [argv],rdx
    mov [env], r8

    ; Get this threads local allocation heap
    call GetProcessHeap
    mov [processHeap], rax

    ; Get command line arguments
    call _create_args
    call _create_envs

    ; Load the handle for standard output
    mov   ecx, STD_OUTPUT_HANDLE
    call  GetStdHandle
    mov   [rel stdOutputHandle], rax

    mov   ecx, STD_ERROR_HANDLE
    call  GetStdHandle
    mov   [rel stdErrorHandle], rax

    mov   ecx, STD_INPUT_HANDLE
    call  GetStdHandle
    mov   [rel stdInputHandle], rax

    ; Initialize the error code
    mov  r15, 0
    mov qword [allocation_count], 0

    ; Setup tick timer
    call _get_tick_freq
    call _get_ticks
    mov [start_ticks], rax
    leave
    ret

; assert will verify that the first arbument [rsp] is true (not 0)
; with optional additional parameters in [rsp+8], [rsp+16]...
; Stack; <bool><messageptr><arg1><arg2>..
; rbx should contain the size of the stack. (number of arguments-1) * 8.
; NB: Assert will append LF after the message.
global _assert
_assert:
    mov rax, [rsp+8]
    or rax, rax           ; Set z-flag if rax is zero
    jz .L1                ; Jump if the bool argument was false
    ret                   ; Returns if assert(true)
.L1:

    push rbp
    mov rbp, rsp          ; Setup new frame pointer
    and rsp, -16          ; Align stack by clearing the 4 lsb
    sub rsp, 96           ; Reserve space for arguments to the called function

    mov r15, 99           ; Set error code - assert failed
    sub rbx, 8
    or bx, bx             ; Check if bx=0 (no string given)
    jnz .L5
    mov bx, 8
    mov rcx, default_assert_mess
    jmp .L4
.L5:

    mov rcx, [rbp+24]    ; rcx = First argument: format string
    add rcx, 8           ; Skip length/capacity of string
    sub rbx, 8
    or rbx, rbx
    jz .L2
.L4:
    mov rdx, [rbp+32]    ; dx = Second argument
    sub rbx, 8
    jc .L2

    mov r8,  [rbp+40]    ; r8 = Third argument
    sub rbx, 8
    jc .L2

    mov r9,  [rbp+48]    ; r9 = Forth argument
    sub rbx, 8
    jc .L2

    mov rsi, [rbp+56]    ; Fifth argument onto stack
    mov [rsp+32], rsi
    sub rbx, 8
    jc .L2

    mov rsi, [rbp+64]
    mov [rsp+40], rsi     ; Sixth argument onto stack
    sub rbx, 8
    jc .L2

    mov rsi, [rbp+72]
    mov [rsp+48], rsi     ; Seventh argument onto stack
    sub rbx, 8
    jc .L2

    mov rsi, [rbp+80]
    mov [rsp+56], rsi     ; Eight argument onto stack
    sub rbx, 8
    jc .L2

    mov rsi, [rbp+88]
    mov [rsp+64], rsi     ; Ninth argument onto stack
    sub rbx, 8
    jc .L2

.L2:
    call printf

    mov rcx, crlf_str
    call printf

    leave
    ret

; invert_err will set err to zero if there was an error
; and sett error to 100 if there was no errors.
; This is used during testing to test expected assert errors.
_invert_err:
    or r15, r15
    jnz .L1
    mov r15, 100
    ret
.L1:
    mov r15, 0
    ret

; syscall will call any dll function that is reachable
; The address of the function should be in rdi, arg count *8 in rbx
; All parameters should be on the stack
; The result, if any, is in rax (not on stack).
_syscall:
    push rbp              ; Save old frame pointer
    mov rbp, rsp          ; Setup new frame pointer
    and rsp, -16          ; Align stack by clearing the 4 lsb
    sub rsp, 128          ; Reserve space for arguments to the called function
    mov rcx, [rbp+16]     ; rcx = First argument
    mov rdx, [rbp+24]    ; dx = Second argument
    mov r8,  [rbp+32]    ; r8 = Third argument
    mov r9,  [rbp+40]    ; r9 = Forth argument

    movss xmm0,[rbp+16]
    movss xmm1,[rbp+24]
    movss xmm2,[rbp+32]
    movss xmm3,[rbp+40]

    sub rbx, 33
    jc .L3

    mov rsi, [rbp+48]    ; Fifth argument onto stack
    mov [rsp+32], rsi
    sub rbx, 8
    jc .L3

    mov rsi, [rbp+56]
    mov [rsp+40], rsi     ; Sixth argument onto stack
    sub rbx, 8
    jc .L3

    mov rsi, [rbp+64]
    mov [rsp+48], rsi     ; Seventh argument onto stack
    sub rbx, 8
    jc .L3

    mov rsi, [rbp+72]
    mov [rsp+56], rsi     ; Eight argument onto stack
    sub rbx, 8
    jc .L3

    mov rsi, [rbp+80]
    mov [rsp+64], rsi     ; Nineth argument onto stack
    sub rbx, 8
    jc .L3

    mov rsi, [rbp+88]
    mov [rsp+72], rsi     ; Tenth argument onto stack
    sub rbx, 8
    jc .L3

    mov rsi, [rbp+96]
    mov [rsp+80], rsi     ; Eleventh argument onto stack
    sub rbx, 8
    jc .L3

    mov rsi, [rbp+104]
    mov [rsp+88], rsi     ; Twelvth argument onto stack
    sub rbx, 8
    jc .L3

.L3:
    call rdi
    leave
    ret

_exit:
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    and rsp, -16                     ; Align stack by clearing the 4 lsb
    sub rsp, 32                      ; Reserve shadow space
    mov rcx, rax
    call ExitProcess
    leave
    ret

; Calculate length of C-string pointed to by rax and return length in rax
; Will destroy rcx an rdi
_cstrlen:
    mov rdi, rax
    xor rax, rax
    mov rcx, -1
    cld
    repne scasb
    not rcx
    dec rcx
    mov rax, rcx
    ret

; strlen will calculate the length of a 0-terminated C-string at [rax]
; This function uses jkv calling conventions with parameters on the stack
cstrlen:
    push rbp                         ; Prologue: Save frame pointer
    mov rbp, rsp                     ; Prologue: Setup new frame pointer.
    mov rax, [rbp+16]
    mov rdi, [rax]
    xor   rax,rax      ; compare to zero
    mov   rcx,-1       ;limit scan length
    cld
    repne scasb
    not rcx
    dec   rcx          ;minus one for rep going too far by one
    mov [rbp+24], rcx
    leave
    ret

; Convert a C-string pointed to by rax into a standard const string with cap=0
; Return pointer to new string in rax. Uses r13, r14, rsi, rdi, rcx
_cstr_to_string:
    mov r13, rax
    call _cstrlen    ; Will destroy rcx an rdi
    mov r14, rax     ; Save length in r14
    add rax, 9
    call _alloc      ; Returns pointer in rax
    push rax
    mov rdi, rax
    mov [rdi], r14   ; Copy length into first 8 bytes of new string
    add rdi, 8
    mov rcx, r14          ; Initialzie rcx with string count
    mov rsi, r13
    cld
    rep movsb             ; Copy bytes into new string in rdi
    inc rdi
    mov byte [rdi], 0
    pop rax
    ret

; Create a slice of strings with command line arguments.
; r12 counts arguments to be copied
; r11 points to output slice elements
; r10 points to input c-string array in argv[]
_create_args:
    ; Read in command line arguments to argc and argv variables.
    mov r12, [argc]  ; Number of arguments will be length of slize
    mov rax, r12     ; Len into rax
    imul rax, 8      ; Calculate slize size
    add rax, 8       ; Calculate slize size
    call _alloc      ; Allocate slize
    mov [args], rax  ; Save slice in global variable args
    mov r11, rax     ; r11 points to the new slice's content.
    mov [r11], r12   ; Set slice length
    add r11, 8       ; Point to first string in slice
    mov r10, [argv]  ; r10 points to the first argv string pointer
    ; Now we can add the strings in a loop over the argv list
.loop:
    mov rax, [r10]         ; Point to the argv string itself
    push r10
    push r11
    call _cstr_to_string   ; Convert to string. New string in rax. Uses  r13, r14, rsi, rdi. Rax will point to new string
    pop r11
    pop r10
    mov [r11], rax         ; Save new string in slice
    add r10, 8             ; Next string pointer in slice
    add r11, 8             ; next argv
    dec r12                ; Count args
    jnz .loop
    ret

; Create a slice of strings with environment string
; r12 counts arguments to be copied
; r11 points to output slice elements
; r10 points to input c-string array in argv[]
_create_envs:
    mov r10, [env]   ; r10 points to the first env string pointer
    xor r12, r12
.countenv:
    mov rax, [r10]
    or rax, rax
    jz .endenvcount
    inc r12
    add r10, 8
    jmp .countenv
.endenvcount:
    mov [envc], r12

    mov r10, [env]   ; r10 points to the first env string pointer
    ; mov r12, 5       ; Number of arguments will be length of slize
    mov rax, r12     ; Len into rax
    imul rax, 8      ; Calculate slize size
    add rax, 8       ; Calculate slize size
    call _alloc      ; Allocate slize
    mov [envs], rax  ; Save slice in global variable args
    mov r11, rax     ; r11 points to the new slice's content.
    mov [r11], r12   ; Set slice length
    add r11, 8       ; Point to first string in slice
    mov r10, [env]   ; r10 points to the first argv string pointer
    ; Now we can add the strings in a loop over the argv list
.loop:
    mov rax, [r10]         ; Point to the argv string itself
    push r10
    push r11
    call _cstr_to_string   ; Convert to string. New string in rax. Uses  r13, r14, rsi, rdi. Rax will point to new string
    pop r11
    pop r10
    mov [r11], rax         ; Save new string in slice
    add r10, 8             ; Next string pointer in slice
    add r11, 8             ; next argv
    dec r12                ; Count args
    jnz .loop
    ret

