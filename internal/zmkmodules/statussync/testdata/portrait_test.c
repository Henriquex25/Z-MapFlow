/* SPDX-License-Identifier: MIT */
#include <zmapflow/portrait.h>
#include <assert.h>
#include <string.h>

int main(void) {
    /* Reading-direction landmarks, independent of the exhaustive reference:
     * logical top-left goes to native top-right, bottom-left to top-left. */
    uint8_t corners[512] = {0};
    zms_portrait_pixel(corners,0,0,true,false,true,true);
    zms_portrait_pixel(corners,31,0,true,false,true,true);
    zms_portrait_pixel(corners,0,127,true,false,true,true);
    zms_portrait_pixel(corners,31,127,true,false,true,true);
    assert(corners[15] == 1 && corners[511] == 1);
    assert(corners[0] == 128 && corners[496] == 128);
    for (int vtiled=0; vtiled<2; vtiled++) for (int msb=0; msb<2; msb++) for(int mono10=0; mono10<2; mono10++) {
        uint8_t storage[514];
        memset(storage,0xa5,sizeof(storage));
        uint8_t *frame = storage+1;
        memset(frame,mono10 ? 0 : 255,512);
        /* A single pixel, corners and every byte/bit boundary; preserve neighbors. */
        for(int x=0;x<32;x++) for(int y=0;y<128;y++) {
            zms_portrait_pixel(frame,x,y,true,vtiled,msb,mono10);
            int px=127-y, py=x;
            for(int i=0;i<512;i++) {
                int idx=vtiled ? px+py/8*128 : px/8+py*16;
                int bit=vtiled ? py%8 : px%8; if(msb)bit=7-bit;
                uint8_t want=mono10 ? 0 : 255;
                if(i==idx)want ^= 1U<<bit;
                assert(frame[i]==want);
            }
            zms_portrait_pixel(frame,x,y,false,vtiled,msb,mono10);
        }
        zms_portrait_pixel(frame,-1,0,true,vtiled,msb,mono10);
        zms_portrait_pixel(frame,32,0,true,vtiled,msb,mono10);
        zms_portrait_pixel(frame,0,128,true,vtiled,msb,mono10);
        assert(storage[0]==0xa5 && storage[513]==0xa5);
    }
    return 0;
}
