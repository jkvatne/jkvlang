; opengl_win.asm
; Assemble: nasm -f win64 opengl_win.asm -o opengl_win.obj
; Link:     link opengl_win.obj /subsystem:windows /entry:main kernel32.lib user32.lib gdi32.lib opengl32.lib

default rel

extern GetModuleHandleA
extern RegisterClassExA
extern CreateWindowExA
extern ShowWindow
extern DefWindowProcA
extern PeekMessageA
extern TranslateMessage
extern DispatchMessageA
extern PostQuitMessage
extern ExitProcess
extern GetDC
extern ChoosePixelFormat
extern SetPixelFormat
extern SwapBuffers
extern wglCreateContext
extern wglMakeCurrent
extern glClearColor
extern glClear

; Windows Constants
%define CS_OWNDC            0x0020
%define WS_OVERLAPPEDWINDOW 0x00CF0000
%define WS_VISIBLE          0x10000000
%define CW_USEDEFAULT       0x80000000
%define SW_SHOW             5
%define WM_DESTROY          0x0002
%define WM_QUIT             0x0012
%define PM_REMOVE           0x0001

; Pixel Format Constants
%define PFD_DRAW_TO_WINDOW  0x00000004
%define PFD_SUPPORT_OPENGL  0x00000020
%define PFD_DOUBLEBUFFER    0x00000001
%define PFD_TYPE_RGBA       0
%define PFD_MAIN_PLANE      0

; OpenGL Constants
%define GL_COLOR_BUFFER_BIT 0x00004000

section .data
    className   db "NASM_OpenGL_Class", 0
    windowTitle db "NASM x64 OpenGL Window", 0

    ; Background Color: Teal/Cyan (R, G, B, A)
    bg_r        dd 0.1
    bg_g        dd 0.4
    bg_b        dd 0.5
    bg_a        dd 1.0

    align 8
    wc:
        dd 80                   ; cbSize (sizeof(WNDCLASSEXA))
        dd CS_OWNDC             ; style
        dq WndProc              ; lpfnWndProc
        dd 0                    ; cbClsExtra
        dd 0                    ; cbWndExtra
        dq 0                    ; hInstance (filled at runtime)
        dq 0                    ; hIcon
        dq 0                    ; hCursor
        dq 0                    ; hbrBackground
        dq 0                    ; lpszMenuName
        dq className            ; lpszClassName
        dq 0                    ; hIconSm

    align 8
    pfd:
        dw 40                   ; nSize (sizeof(PIXELFORMATDESCRIPTOR))
        dw 1                    ; nVersion
        dd PFD_DRAW_TO_WINDOW | PFD_SUPPORT_OPENGL | PFD_DOUBLEBUFFER
        db PFD_TYPE_RGBA        ; iPixelType
        db 32                   ; cColorBits
        db 0, 0, 0, 0, 0, 0     ; Color bits/shifts (ignored)
        db 0, 0                 ; Alpha bits/shift
        db 0, 0, 0, 0, 0        ; Accum bits
        db 24                   ; cDepthBits
        db 8                    ; cStencilBits
        db 0                    ; cAuxBuffers
        db PFD_MAIN_PLANE       ; iLayerType
        db 0                    ; bReserved
        dd 0, 0, 0              ; Layer, Visible, Damage masks

section .bss
    hdc         resq 1
    hglrc       resq 1
    msg         resb 48         ; sizeof(MSG) is 48 bytes on x64

section .text
    global main

; ------------------------------------------------------------------------------
; Window Procedure
; RCX = hWnd, RDX = uMsg, R8 = wParam, R9 = lParam
; ------------------------------------------------------------------------------
WndProc:
    sub rsp, 40                 ; Shadow space (32) + 8 bytes for 16-byte stack alignment

    cmp edx, WM_DESTROY
    je .on_destroy

    call DefWindowProcA
    add rsp, 40
    ret

.on_destroy:
    xor ecx, ecx                ; Exit code 0
    call PostQuitMessage
    xor eax, eax                ; Return 0
    add rsp, 40
    ret

; ------------------------------------------------------------------------------
; Main Entry Point
; ------------------------------------------------------------------------------
main:
    ; Align stack to 16 bytes and allocate space for shadow space (32) + stack args (64)
    sub rsp, 104

    ; 1. Get Module Handle
    xor ecx, ecx
    call GetModuleHandleA
    mov [wc + 24], rax          ; Store hInstance in WNDCLASSEXA

    ; 2. Register Window Class
    lea rcx, [wc]
    call RegisterClassExA

    ; 3. Create Window
    xor ecx, ecx                ; dwExStyle = 0
    lea rdx, [className]        ; lpClassName
    lea r8, [windowTitle]       ; lpWindowName
    mov r9d, WS_OVERLAPPEDWINDOW | WS_VISIBLE
    mov dword [rsp + 32], CW_USEDEFAULT ; X
    mov dword [rsp + 40], CW_USEDEFAULT ; Y
    mov dword [rsp + 48], 800           ; nWidth
    mov dword [rsp + 56], 600           ; nHeight
    mov qword [rsp + 64], 0             ; hWndParent
    mov qword [rsp + 72], 0             ; hMenu
    mov rax, [wc + 24]
    mov [rsp + 80], rax                 ; hInstance
    mov qword [rsp + 88], 0             ; lpParam
    call CreateWindowExA
    mov rbx, rax                ; Save hWnd in RBX (non-volatile register)

    ; 4. Setup OpenGL Context
    mov rcx, rbx                ; hWnd
    call GetDC
    mov [hdc], rax

    mov rcx, [hdc]
    lea rdx, [pfd]
    call ChoosePixelFormat

    mov rcx, [hdc]
    mov edx, eax                ; Pixel format index returned by ChoosePixelFormat
    lea r8, [pfd]
    call SetPixelFormat

    mov rcx, [hdc]
    call wglCreateContext
    mov [hglrc], rax

    mov rcx, [hdc]
    mov rdx, [hglrc]
    call wglMakeCurrent

    ; 5. Main Render & Message Loop
.msg_loop:
    lea rcx, [msg]
    xor edx, edx                ; hWnd = NULL (all window messages)
    xor r8d, r8d                ; wMsgFilterMin = 0
    xor r9d, r9d                ; wMsgFilterMax = 0
    mov dword [rsp + 32], PM_REMOVE
    call PeekMessageA

    test eax, eax
    jz .render                  ; If no messages, proceed to OpenGL rendering

    cmp dword [msg + 8], WM_QUIT ; msg.message == WM_QUIT?
    je .exit_app

    lea rcx, [msg]
    call TranslateMessage

    lea rcx, [msg]
    call DispatchMessageA
    jmp .msg_loop

.render:
    ; Set Clear Color (Floats are passed in XMM0-XMM3 in Windows x64 ABI)
    movss xmm0, [bg_r]
    movss xmm1, [bg_g]
    movss xmm2, [bg_b]
    movss xmm3, [bg_a]
    call glClearColor

    ; Clear the screen
    mov ecx, GL_COLOR_BUFFER_BIT
    call glClear

    ; Swap front and back buffers
    mov rcx, [hdc]
    call SwapBuffers
    jmp .msg_loop

.exit_app:
    xor ecx, ecx                ; Exit code 0
    call ExitProcess
