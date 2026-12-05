/// The spacing scale, the desktop's (ui_space.go): every gap and inset is
/// one of these, so blocks line up and keep one rhythm.
const space1 = 4.0; // within a control: a label and its count
const space2 = 8.0; // between controls of one group: a field and its button
const space3 = 12.0; // between a group's lines: a note under its controls
const space4 = 16.0; // around a group: the room above and below a block
const space5 = 24.0; // between groups that need air

/// Every block's left and right inset on a phone. The desktop's is 24; a
/// phone's narrow width keeps the 16 its pages have always had.
const paneX = space4;

/// A row of controls a finger presses: a filter box, its buttons, segments.
/// The desktop's are 32 high, for a pointer; a finger needs about 40.
const controlH = 40.0;

/// The controls by the thumb, in a card's foot and a page's dock.
const touchH = 44.0;
